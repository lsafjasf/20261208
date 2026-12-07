// Package stats 只使用 Go 标准库实现差异分析所需的统计检验。
package stats

import "math"

// ZTestProportions 对两个独立样本的正确率做双尾 z 检验。
// n1/x1 为参考群体，n2/x2 为目标群体，返回 z 值与双尾 p 值。
func ZTestProportions(n1, x1 int, n2, x2 int) (z, p float64) {
	if n1 == 0 || n2 == 0 {
		return 0, 1
	}
	p1 := float64(x1) / float64(n1)
	p2 := float64(x2) / float64(n2)
	pooled := float64(x1+x2) / float64(n1+n2)
	se := math.Sqrt(pooled * (1 - pooled) * (1/float64(n1) + 1/float64(n2)))
	if se == 0 {
		return 0, 1
	}
	z = (p2 - p1) / se
	p = 2 * (1 - normalCDF(math.Abs(z)))
	return z, p
}

// ChiSquareHomogeneity 对选项分布做 r×c 卡方同质性检验。
// observed[row] 为某群体在各选项上的计数；返回卡方统计量、自由度与 p 值，
// 以及期望频数是否低于可信下限（低于时调用方应标记检验不可靠）。
func ChiSquareHomogeneity(observed [][]int) (chi2 float64, df int, p float64, lowExpected bool, minExpected float64) {
	rows := len(observed)
	if rows < 2 {
		return 0, 0, 1, false, 0
	}
	cols := len(observed[0])
	rowTotals := make([]float64, rows)
	colTotals := make([]float64, cols)
	var total float64
	for i := range observed {
		for j := range observed[i] {
			v := float64(observed[i][j])
			rowTotals[i] += v
			colTotals[j] += v
			total += v
		}
	}
	if total == 0 {
		return 0, (rows - 1) * (cols - 1), 1, true, 0
	}
	minExpected = math.Inf(1)
	for i := range observed {
		for j := range observed[i] {
			expected := rowTotals[i] * colTotals[j] / total
			if expected < minExpected {
				minExpected = expected
			}
			if expected > 0 {
				chi2 += math.Pow(float64(observed[i][j])-expected, 2) / expected
			}
		}
	}
	df = (rows - 1) * (cols - 1)
	p = 1 - chiSquareCDF(chi2, df)
	return chi2, df, p, minExpected < 5, minExpected
}

func normalCDF(x float64) float64 {
	return 0.5 * (1 + math.Erf(x/math.Sqrt2))
}

// chiSquareCDF 使用正则化下不完全伽马函数 P(df/2, x/2) 计算卡方分布 CDF。
func chiSquareCDF(x float64, df int) float64 {
	if x <= 0 || df <= 0 {
		return 0
	}
	return regularizedGammaP(float64(df)/2, x/2)
}

// regularizedGammaP 用级数展开（a<x+1）或连分式展开计算 P(a,x)。
func regularizedGammaP(a, x float64) float64 {
	if x <= 0 {
		return 0
	}
	if x < a+1 {
		term := 1 / a
		sum := term
		for n := 1; n < 1000; n++ {
			term *= x / (a + float64(n))
			sum += term
			if math.Abs(term) < math.Abs(sum)*1e-12 {
				break
			}
		}
		return sum * math.Exp(-x+a*math.Log(x)-logGamma(a))
	}
	return 1 - regularizedGammaQ(a, x)
}

// regularizedGammaQ 用 Lentz 连分式计算 Q(a,x)=1-P(a,x)。
func regularizedGammaQ(a, x float64) float64 {
	const tiny = 1e-30
	b := x + 1 - a
	c := 1 / tiny
	d := 1 / b
	h := d
	for i := 1; i < 1000; i++ {
		an := -float64(i) * (float64(i) - a)
		b += 2
		d = an*d + b
		if math.Abs(d) < tiny {
			d = tiny
		}
		c = b + an/c
		if math.Abs(c) < tiny {
			c = tiny
		}
		d = 1 / d
		delta := d * c
		h *= delta
		if math.Abs(delta-1) < 1e-12 {
			break
		}
	}
	return math.Exp(-x+a*math.Log(x)-logGamma(a)) * h
}

// logGamma 直接复用标准库的 math.Lgamma（只取对数值，忽略符号）。
func logGamma(x float64) float64 {
	v, _ := math.Lgamma(x)
	return v
}
