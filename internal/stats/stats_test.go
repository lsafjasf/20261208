package stats

import (
	"math"
	"testing"
)

func approxEq(t *testing.T, name string, got, want, tol float64) {
	t.Helper()
	if math.Abs(got-want) > tol {
		t.Errorf("%s = %v, want %v (tol %v)", name, got, want, tol)
	}
}

func TestZTestProportions(t *testing.T) {
	// 60/100 vs 40/100：z ≈ -2.828，双尾 p ≈ 0.00468。
	z, p := ZTestProportions(100, 60, 100, 40)
	approxEq(t, "z", z, -2.8284, 0.001)
	approxEq(t, "p", p, 0.00468, 0.0005)

	// 相同比例应不显著。
	_, p2 := ZTestProportions(50, 25, 80, 40)
	approxEq(t, "p-equal", p2, 1, 1e-9)

	// 空样本安全返回。
	z3, p3 := ZTestProportions(0, 0, 10, 5)
	approxEq(t, "empty-z", z3, 0, 0)
	approxEq(t, "empty-p", p3, 1, 0)
}

func TestChiSquareHomogeneity(t *testing.T) {
	// [[10,20],[20,10]]：chi2 ≈ 6.667，df=1，p ≈ 0.00982。
	chi2, df, p, low, minExp := ChiSquareHomogeneity([][]int{{10, 20}, {20, 10}})
	approxEq(t, "chi2", chi2, 6.6667, 0.001)
	if df != 1 {
		t.Fatalf("df = %d, want 1", df)
	}
	approxEq(t, "p", p, 0.00982, 0.0005)
	if low {
		t.Error("expected min expected count >= 5")
	}
	approxEq(t, "minExp", minExp, 15, 1e-9)

	// 小期望频数应触发不可靠标记。
	_, _, _, low2, _ := ChiSquareHomogeneity([][]int{{1, 0}, {0, 40}})
	if !low2 {
		t.Error("expected lowExpected flag for sparse table")
	}
}

func TestChiSquareCDF(t *testing.T) {
	// 自由度 1 的 95% 临界值为 3.841。
	approxEq(t, "cdf-df1", chiSquareCDF(3.841, 1), 0.95, 0.002)
	// 自由度 2 的 95% 临界值为 5.991。
	approxEq(t, "cdf-df2", chiSquareCDF(5.991, 2), 0.95, 0.002)
	// 自由度 4 的中位数约为 3.357。
	approxEq(t, "cdf-df4-median", chiSquareCDF(3.357, 4), 0.5, 0.005)
}
