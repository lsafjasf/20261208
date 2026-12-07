package review

import (
	"fmt"
	"os"
	"path/filepath"
	"reflect"
	"strings"
)

type DemoStep struct {
	Name   string `json:"name"`
	Detail string `json:"detail"`
	Pass   bool   `json:"pass"`
}

type DemoUpgrade struct {
	Rejudged int           `json:"rejudged"`
	Skipped  int           `json:"skipped"`
	Report   UpgradeReport `json:"report"`
}

type DemoReport struct {
	Steps    []DemoStep    `json:"steps"`
	Queue    QueueSnapshot `json:"queue"`
	Training TrainingSet   `json:"training"`
	Upgrade  DemoUpgrade   `json:"upgrade"`
	Passed   bool          `json:"passed"`
}

func RunDemo(dir string) (DemoReport, error) {
	report := DemoReport{}
	step := func(name string, pass bool, detail string) {
		report.Steps = append(report.Steps, DemoStep{Name: name, Detail: detail, Pass: pass})
	}
	mock, err := BuildMock(dir)
	if err != nil {
		return report, err
	}
	step("本地 mock", true, fmt.Sprintf("%d images, %d candidates, %d boundary candidates",
		mock.Images, mock.Candidates, mock.BoundaryCandidates))
	service, err := NewService(dir)
	if err != nil {
		return report, err
	}

	initialQueue, err := service.BuildQueue()
	if err != nil {
		return report, err
	}
	boundaryItem, boundaryQueued := queueItem(initialQueue.Items, "CD-EDGE-01")
	step("边界图片进入复查", boundaryQueued && boundaryItem.BoundaryMock,
		fmt.Sprintf("CD-EDGE-01 queued=%v source=boundary-mock", boundaryQueued))

	first, err := service.RecordReview(ReviewInput{
		CandidateID: "CD-WELD-01", Label: "scratch", DefectDisposition: DispositionRework,
		LabelSource: SourceManualReview, OperatorID: "op-li",
		OriginalBox: Rect{80, 90, 160, 24}, Note: "先按拉丝返修",
	})
	if err != nil {
		return report, err
	}
	second, err := service.RecordReview(ReviewInput{
		CandidateID: "CD-WELD-01", Label: "stain", DefectDisposition: DispositionAccept,
		LabelSource: SourceManualReview, OperatorID: "op-wang",
		OriginalBox: Rect{80, 90, 160, 24}, Note: "看起来像污渍",
	})
	if err != nil {
		return report, err
	}
	conflictSnapshot, err := service.Snapshot()
	if err != nil {
		return report, err
	}
	involvedConflict := false
	for _, existing := range conflictSnapshot.Reviews {
		if existing.ID == first.Review.ID && existing.Status == LabelConflict {
			involvedConflict = true
		}
	}
	step("冲突单列待裁定", involvedConflict && second.Review.Status == LabelConflict &&
		second.Conflict != nil && second.Conflict.Status == ConflictPending,
		fmt.Sprintf("conflict=%s reviews=%d", conflictID(second.Conflict),
			len(conflictReviews(second.Conflict))))
	conflictSet, err := service.ExportTraining()
	if err != nil {
		return report, err
	}
	step("冲突标签不进训练", len(conflictSet.Labels) == 0,
		fmt.Sprintf("training labels after unresolved conflict=%d", len(conflictSet.Labels)))

	if second.Conflict == nil {
		return report, fmt.Errorf("expected conflict")
	}
	adjudication, err := service.Adjudicate(AdjudicateInput{
		ConflictID: second.Conflict.ID, Label: "scratch", DefectDisposition: DispositionScrap,
		OperatorID: "op-qa", Note: "按拉丝判废，冲突以裁定为准",
	})
	if err != nil {
		return report, err
	}
	step("裁定后成为唯一确认标签", adjudication.Status == LabelConfirmed &&
		adjudication.LabelSource == SourceAdjudication &&
		adjudication.ImageVersion == 1 &&
		adjudication.OriginalBox == (Rect{80, 90, 160, 24}),
		fmt.Sprintf("review=%s operator=%s box=%s", adjudication.ID,
			adjudication.OperatorID, adjudication.OriginalBox.String()))
	adjudicatedSet, err := service.ExportTraining()
	if err != nil {
		return report, err
	}
	step("训练导出绑定来源/操作者/坐标", trainingBound(adjudicatedSet.Labels) &&
		len(adjudicatedSet.Labels) == 1,
		fmt.Sprintf("labels=%d label_source=%s operator=%s box=%s",
			len(adjudicatedSet.Labels), labelSource(adjudicatedSet.Labels),
			operatorID(adjudicatedSet.Labels), labelBox(adjudicatedSet.Labels)))

	boundaryReview, err := service.RecordReview(ReviewInput{
		CandidateID: "CD-EDGE-01", Label: "burr", DefectDisposition: DispositionRework,
		LabelSource: SourceBoundaryMock, OperatorID: "op-edge",
		OriginalBox: Rect{0, 232, 8, 8},
		Zoom:        &ZoomBinding{Box: Rect{0, 232, 8, 8}, Scale: 8, Width: 64, Height: 64},
		Note:        "边缘小瑕疵放大后复核",
	})
	if err != nil {
		return report, err
	}
	step("人工复查绑定原图版本", boundaryReview.Review.ImageVersion == 1 &&
		boundaryReview.Review.ImageSHA256 != "" &&
		boundaryReview.Review.OriginalBox == (Rect{0, 232, 8, 8}) &&
		boundaryReview.Review.Zoom != nil,
		fmt.Sprintf("image=%s v%d box=%s zoom=%dx", boundaryReview.Review.ImageID,
			boundaryReview.Review.ImageVersion, boundaryReview.Review.OriginalBox.String(),
			boundaryReview.Review.Zoom.Scale))

	dentReview, err := service.RecordReview(ReviewInput{
		CandidateID: "CD-DENT-A1", Label: "dent", DefectDisposition: DispositionScrap,
		ImageVerdict: DispositionScrap, LabelSource: SourceManualReview, OperatorID: "op-li",
		OriginalBox: Rect{40, 50, 80, 20}, Note: "整图已人工判废",
	})
	if err != nil {
		return report, err
	}
	beforeUpgrade, err := service.Snapshot()
	if err != nil {
		return report, err
	}
	dentImage, _ := beforeUpgrade.ImageVersion("IMG-DENT-A", 1)
	dentDetail := "IMG-DENT-A v1 missing"
	if dentImage != nil {
		dentDetail = fmt.Sprintf("IMG-DENT-A v1 verdict=%s by=%s",
			dentImage.ManualVerdict, dentImage.VerdictBy)
	}
	step("人工判废写入原图版本", dentReview.Review.ImageVerdict == DispositionScrap &&
		dentImage != nil && dentImage.ManualVerdict == DispositionScrap &&
		dentImage.VerdictBy == "op-li",
		dentDetail)

	similarQueue, err := service.BuildQueue()
	if err != nil {
		return report, err
	}
	itemA, okA := queueItem(similarQueue.Items, "CD-DENT-A2")
	itemB, okB := queueItem(similarQueue.Items, "CD-DENT-B2")
	_, dentA1Queued := queueItem(similarQueue.Items, "CD-DENT-A1")
	step("相似瑕疵不再同优先级", okA && okB && !dentA1Queued &&
		itemA.Priority > itemB.Priority &&
		itemA.Category == itemB.Category && itemA.Confidence == itemB.Confidence,
		fmt.Sprintf("same category/confidence %s %.2f priority A=%.2f B=%.2f",
			itemA.Category, itemA.Confidence, itemA.Priority, itemB.Priority))

	zoomInfo, err := demoZoom(dir, beforeUpgrade)
	if err != nil {
		return report, err
	}
	point, err := MapZoomPoint(Rect{0, 232, 8, 8}, 8, 3, 3)
	if err != nil {
		return report, err
	}
	step("放大复查映射回原图坐标", zoomInfo.ZoomWidth == 64 &&
		zoomInfo.ZoomHeight == 64 && point == (Point{0, 232}),
		fmt.Sprintf("zoom=%dx%d mapped(3,3)->(%d,%d)", zoomInfo.ZoomWidth,
			zoomInfo.ZoomHeight, point.X, point.Y))

	preUpgradeSet, err := service.ExportTraining()
	if err != nil {
		return report, err
	}
	upgradeReport, err := service.UpgradeModel("mock-model-v2")
	if err != nil {
		return report, err
	}
	rejudged, skipped := 0, 0
	skippedConfirmed := map[string]bool{}
	for _, action := range upgradeReport.Actions {
		switch action.Action {
		case "rejudged":
			rejudged++
		case "skipped":
			skipped++
			if strings.HasPrefix(action.Reason, "confirmed label from ") {
				skippedConfirmed[action.CandidateID] = true
			}
		}
	}
	afterUpgrade, err := service.Snapshot()
	if err != nil {
		return report, err
	}
	confirmedUnchanged := true
	for _, id := range []string{"CD-WELD-01", "CD-EDGE-01", "CD-DENT-A1"} {
		before, okBefore := beforeUpgrade.CandidateByID(id)
		after, okAfter := afterUpgrade.CandidateByID(id)
		if !okBefore || !okAfter || !reflect.DeepEqual(before.History, after.History) ||
			before.Category != after.Category || before.Confidence != after.Confidence ||
			before.ModelVersion != after.ModelVersion {
			confirmedUnchanged = false
		}
		if !skippedConfirmed[id] {
			confirmedUnchanged = false
		}
	}
	pendingChanged := false
	if pendingCandidate, ok := afterUpgrade.CandidateByID("CD-DENT-B1"); ok {
		pendingChanged = pendingCandidate.ModelVersion == "mock-model-v2" &&
			len(pendingCandidate.History) == 1
	}
	step("升级模型只重判未确认项", confirmedUnchanged && pendingChanged,
		fmt.Sprintf("rejudged=%d skipped=%d confirmed labels untouched", rejudged, skipped))

	postUpgradeSet, err := service.ExportTraining()
	if err != nil {
		return report, err
	}
	step("升级后训练标签保持已确认", reflect.DeepEqual(preUpgradeSet.Labels, postUpgradeSet.Labels) &&
		trainingBound(postUpgradeSet.Labels) && len(postUpgradeSet.Labels) == 3,
		fmt.Sprintf("before=%d after=%d", len(preUpgradeSet.Labels),
			len(postUpgradeSet.Labels)))

	finalQueue, err := service.BuildQueue()
	if err != nil {
		return report, err
	}
	allFiles := true
	for _, name := range []string{
		imagesFile, candidatesFile, reviewsFile, conflictsFile, rulesFile,
		queueFile, trainingFile, upgradeFile,
	} {
		if _, err := os.Stat(filepath.Join(dir, name)); err != nil {
			allFiles = false
		}
	}
	step("JSON 审计文件齐全", allFiles,
		"images, candidates, reviews, conflicts, rules, queue, training and upgrade report")

	report.Queue = finalQueue
	report.Training = postUpgradeSet
	report.Upgrade = DemoUpgrade{Rejudged: rejudged, Skipped: skipped, Report: upgradeReport}
	report.Passed = true
	for _, item := range report.Steps {
		if !item.Pass {
			report.Passed = false
		}
	}
	return report, nil
}

func demoZoom(dir string, store Store) (ZoomInfo, error) {
	imageRecord, ok := store.CurrentImage("IMG-EDGE-01")
	if !ok {
		return ZoomInfo{}, fmt.Errorf("%w: IMG-EDGE-01", ErrNotFound)
	}
	sourcePath := imageRecord.Path
	if !filepath.IsAbs(sourcePath) {
		sourcePath = filepath.Join(dir, sourcePath)
	}
	return ZoomRegion(sourcePath, filepath.Join(dir, "zooms", "edge-01-boundary.png"),
		Rect{0, 232, 8, 8}, 8)
}

func queueItem(items []QueueItem, candidateID string) (QueueItem, bool) {
	for _, item := range items {
		if item.CandidateID == candidateID {
			return item, true
		}
	}
	return QueueItem{}, false
}

func conflictID(conflict *Conflict) string {
	if conflict == nil {
		return ""
	}
	return conflict.ID
}

func conflictReviews(conflict *Conflict) []string {
	if conflict == nil {
		return nil
	}
	return conflict.ReviewIDs
}

func trainingBound(labels []TrainingLabel) bool {
	for _, label := range labels {
		if label.LabelSource == "" || label.OperatorID == "" ||
			label.ImageID == "" || label.ImageSHA256 == "" ||
			label.OriginalBox.Width <= 0 || label.OriginalBox.Height <= 0 {
			return false
		}
	}
	return true
}

func labelSource(labels []TrainingLabel) string {
	if len(labels) == 0 {
		return ""
	}
	return string(labels[0].LabelSource)
}

func operatorID(labels []TrainingLabel) string {
	if len(labels) == 0 {
		return ""
	}
	return labels[0].OperatorID
}

func labelBox(labels []TrainingLabel) string {
	if len(labels) == 0 {
		return ""
	}
	return labels[0].OriginalBox.String()
}
