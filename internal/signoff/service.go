package signoff

import (
	"errors"
	"fmt"
	"time"

	"evidenceledger/internal/domain"
	"evidenceledger/internal/store"
)

// Service 负责登记负责人签核，并把每次签核依据写入独立 JSON 文件。
type Service struct {
	registry *domain.Registry
	store    *store.Store
	now      func() time.Time
}

func NewService(registry *domain.Registry, dataStore *store.Store) *Service {
	return &Service{
		registry: registry,
		store:    dataStore,
		now:      time.Now,
	}
}

// Request 是登记一次签核的输入。Confirmed=false 表示负责人尚未确认，
// 此时记录会保留，但缺口不会因此关闭。
type Request struct {
	MetricID  string
	Owner     string
	Decision  string
	Reason    string
	BasisRefs []string
	Confirmed bool
}

// Record 校验并持久化一次签核，同时把结果并入内存台账。
func (service *Service) Record(request Request) (domain.SignOff, error) {
	metric, ok := service.registry.Metric(request.MetricID)
	if !ok {
		return domain.SignOff{}, fmt.Errorf("指标 %s 不存在", request.MetricID)
	}
	if request.Decision != "approved" && request.Decision != "rejected" {
		return domain.SignOff{}, errors.New("decision 只能是 approved 或 rejected")
	}
	if request.Owner != metric.Owner {
		return domain.SignOff{}, fmt.Errorf("只有负责人 %s 可以签核指标 %s", metric.Owner, metric.ID)
	}

	activeRefs := map[string]bool{}
	for _, ref := range service.registry.EvidenceForMetric(metric.ID) {
		if ref.IsActive(service.registry) {
			activeRefs[ref.ID] = true
		}
	}
	for _, basis := range request.BasisRefs {
		if !activeRefs[basis] {
			return domain.SignOff{}, fmt.Errorf("签核依据 %s 不是该指标当前有效的证据引用", basis)
		}
	}

	createdAt := service.now().UTC()
	id := fmt.Sprintf("signoff-%s-%d", metric.ID, createdAt.UnixNano())
	signOff := domain.SignOff{
		ID:        id,
		MetricID:  metric.ID,
		Owner:     request.Owner,
		Decision:  request.Decision,
		Reason:    request.Reason,
		BasisRefs: append([]string{}, request.BasisRefs...),
		CreatedAt: createdAt,
		Confirmed: request.Confirmed,
	}

	if err := service.store.SaveSignOff(store.SignOffRecord{
		ID:        signOff.ID,
		MetricID:  signOff.MetricID,
		Owner:     signOff.Owner,
		Decision:  signOff.Decision,
		Reason:    signOff.Reason,
		BasisRefs: signOff.BasisRefs,
		Confirmed: signOff.Confirmed,
		CreatedAt: signOff.CreatedAt,
	}); err != nil {
		return domain.SignOff{}, err
	}

	service.registry.SignOffs = append(service.registry.SignOffs, signOff)
	if err := service.store.SaveRegistry(service.registry); err != nil {
		return domain.SignOff{}, err
	}
	return signOff, nil
}
