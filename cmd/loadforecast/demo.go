package main

import (
	"context"
	"fmt"

	"loadforecast/internal/domain"
	"loadforecast/internal/forecast"
	"loadforecast/internal/mock"
)

const curveID = "feeder-north-01"

func runDemo(
	ctx context.Context,
	engine *forecast.Engine,
	src *mock.Source,
) error {
	shocks := src.DefaultShocks()

	fmt.Println("== 1. mock 负荷冲击（天气/排班/检修） ==")
	for _, sh := range shocks {
		fmt.Println(" -", sh.Describe())
	}

	fmt.Println("\n== 2. 建立基线预测版本（未锁定） ==")
	baseline, err := engine.CreateBaseline(ctx, curveID, 12)
	if err != nil {
		return err
	}
	printVersion(baseline)

	fmt.Println("\n== 3. 新观测驱动未锁定曲线更新（逐批继承） ==")
	observations := mock.BuildObservations(baseline.Points[0].At, 12, shocks)
	firstBatch := observations[:4]
	secondBatch := observations[4:8]
	for _, batch := range [][]domain.Observation{firstBatch, secondBatch} {
		for _, obs := range batch {
			res, err := engine.IngestObservation(ctx, curveID, obs)
			if err != nil {
				return err
			}
			fmt.Printf(" - %s -> %s\n", obs.ID, res.Reason)
		}
	}
	preApproval, err := engine.Latest(ctx, curveID)
	if err != nil {
		return err
	}
	printVersion(preApproval)

	fmt.Println("\n== 4. 人工审批调整区间并锁定 ==")
	adjusted := forecast.ScaleInterval(preApproval.Interval, 1.25)
	locked, approval, err := engine.ApproveAdjustment(
		ctx, curveID, adjusted, "dispatcher-li", "寒潮叠加检修，放宽上限")
	if err != nil {
		return err
	}
	printVersion(locked)
	fmt.Printf(" - 审批单 %s：%s -> %s\n",
		approval.ID, approval.BeforeInterval, approval.AfterInterval)

	fmt.Println("\n== 5. 锁定后新观测只入库，不改变锁定曲线 ==")
	for _, obs := range observations[8:10] {
		res, err := engine.IngestObservation(ctx, curveID, obs)
		if err != nil {
			return err
		}
		fmt.Printf(" - %s -> %s\n", obs.ID, res.Reason)
	}

	fmt.Println("\n== 6. 数据版本对比：假设 vs 实际 ==")
	report, err := engine.CompareVersion(ctx, preApproval.Version)
	if err != nil {
		return err
	}
	fmt.Printf(" - 版本 v%d MAE=%.2fMW 最大偏差=%.2fMW 区间越界点=%d/%d\n",
		report.Version, report.MAE, report.MaxAbsDiff,
		report.BandBreaches, report.ComparedPoints)

	fmt.Println("\n== 7. 撤销审批，留下新的锁定版本 ==")
	revoked, rec, err := engine.RevokeApproval(
		ctx, approval.ID, "dispatcher-li", "检修提前结束，恢复审批前区间")
	if err != nil {
		return err
	}
	printVersion(revoked)
	fmt.Printf(" - 审批单 %s 已撤销，撤销留痕版本 v%d\n", rec.ID, rec.RevokeVersion)

	fmt.Println("\n== 8. 撤销后仍为锁定，观测依旧不改动曲线 ==")
	res, err := engine.IngestObservation(ctx, curveID, observations[10])
	if err != nil {
		return err
	}
	fmt.Printf(" - %s -> %s\n", res.Observation.ID, res.Reason)

	final, err := engine.Latest(ctx, curveID)
	if err != nil {
		return err
	}
	fmt.Printf("\n最终状态：最新版本 v%d，locked=%v，区间=%s\n",
		final.Version, final.Locked, final.Interval)
	fmt.Println("JSON 产物见 data/versions.json、data/lineage.json、data/approvals.json、data/observations.json")
	return nil
}

func printVersion(v domain.ForecastVersion) {
	fmt.Printf(" - v%d source=%s locked=%v parent=v%d interval=%s 点数=%d\n",
		v.Version, v.Source, v.Locked, v.ParentVersion, v.Interval, len(v.Points))
	fmt.Printf("   继承说明: %s\n", v.LineageNote)
}
