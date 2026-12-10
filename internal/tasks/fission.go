package tasks

import (
	"fmt"
	"math/bits"
	"path/filepath"

	"github.com/xxww0098/tulai/internal/dedup"
	"github.com/xxww0098/tulai/internal/prompts"
)

// fissionMinDistance：63 位 pHash 中至少这么多位不同（相似度约 74.6% 及以下）才算通过，
// 也就是相似度超过 75% 的才标为需核对。实测同一母图裂变出的、构图明显不同的图两两相似度
// 在 36%～62% 之间，60% 的旧门槛约每 7 对误标 1 对；这里只拦接近复制的结果。
const fissionMinDistance = 16

func validFissionCount(n int) bool {
	return n >= prompts.FissionMinCount && n <= prompts.FissionMaxCount
}

func fissionTooSimilar(a, b uint64) bool {
	return bits.OnesCount64(a^b) < fissionMinDistance
}

func fissionSimilarity(a, b uint64) float64 {
	return 100 * float64(63-bits.OnesCount64(a^b)) / 63
}

// ReviewFissionResults 按 63 位 pHash 检查成功结果：每张先与母图比，再与其他结果两两比。
// fresh 为本轮重试的任务；先保留此前通过检查的结果，再检查新结果。
// 母图读不出或近乎纯色时跳过母图比较。pHash 只衡量低频视觉结构，并不代表语义相似度。
func ReviewFissionResults(items, fresh []Task) []Task {
	out := append([]Task(nil), items...)
	retried := make(map[int]bool, len(fresh))
	for _, task := range fresh {
		retried[task.Index] = true
	}
	var order []int
	if len(fresh) > 0 {
		for i, task := range out {
			if !retried[task.Index] {
				order = append(order, i)
			}
		}
	}
	for i, task := range out {
		if len(fresh) == 0 || retried[task.Index] {
			order = append(order, i)
		}
	}
	type checked struct {
		index int
		sig   dedup.Signature
	}
	var accepted []checked
	mothers := map[string]*dedup.Signature{}
	motherOf := func(task *Task) *dedup.Signature {
		if len(task.Images) != 1 {
			return nil
		}
		path := task.Images[0]
		if sig, ok := mothers[path]; ok {
			return sig
		}
		var out *dedup.Signature
		if sig, err := dedup.PerceptualHashFile(path); err == nil && !sig.Flat {
			out = &sig
		}
		mothers[path] = out
		return out
	}
	for _, i := range order {
		task := &out[i]
		if task.Status != StatusSuccess {
			continue
		}
		if len(task.Results) != 1 {
			task.Status = StatusNeedsReview
			task.Error = "裂变相似度检查失败：每个方向需要一张结果"
			continue
		}
		sig, err := dedup.PerceptualHashFile(task.Results[0])
		if err != nil {
			task.Status = StatusNeedsReview
			task.Error = "裂变相似度检查失败：无法读取结果图片"
			continue
		}
		if mother := motherOf(task); mother != nil && !sig.Flat && fissionTooSimilar(sig.Hash, mother.Hash) {
			task.Status = StatusNeedsReview
			task.Error = fmt.Sprintf("裂变相似度 %.1f%%，与母图超过 75%%（pHash）", fissionSimilarity(sig.Hash, mother.Hash))
			continue
		}
		for _, prior := range accepted {
			if fissionTooSimilar(sig.Hash, prior.sig.Hash) {
				task.Status = StatusNeedsReview
				peer := out[prior.index]
				task.Error = fmt.Sprintf("裂变相似度 %.1f%%，与方向 %d（%s）超过 75%%（pHash）", fissionSimilarity(sig.Hash, prior.sig.Hash), peer.Index, filepath.Base(peer.Results[0]))
				break
			}
		}
		if task.Status == StatusSuccess {
			accepted = append(accepted, checked{index: i, sig: sig})
		}
	}
	return out
}

type fissionCandidate struct {
	index int
	sig   dedup.Signature
}

// pickBestFissionCandidate 在多候选结果中选出与已接受裂变结果（以及母图）视觉结构差异最大的一张，
// 优先非平坦有效图且与所有已保存结果、母图的 pHash 距离都 >= fissionMinDistance，无先验哈希时按距离母图更远择优。
func pickBestFissionCandidate(candidates []fissionCandidate, priorHashes []uint64, motherSig *dedup.Signature) int {
	if len(candidates) == 0 {
		return -1
	}
	if len(candidates) == 1 {
		return candidates[0].index
	}
	bestPos := 0
	bestValid := false
	bestPass := false
	bestMinPrior := -1
	bestMother := -1
	hasPrior := len(priorHashes) > 0
	hasMother := motherSig != nil && !motherSig.Flat

	for pos, c := range candidates {
		valid := !c.sig.Flat
		minPrior := 64
		if hasPrior {
			for _, h := range priorHashes {
				if d := bits.OnesCount64(c.sig.Hash ^ h); d < minPrior {
					minPrior = d
				}
			}
		}
		motherDist := 0
		if hasMother && valid {
			motherDist = bits.OnesCount64(c.sig.Hash ^ motherSig.Hash)
		}
		pass := valid && (!hasPrior || minPrior >= fissionMinDistance) && (!hasMother || motherDist >= fissionMinDistance)
		if pos == 0 ||
			(valid && !bestValid) ||
			(valid == bestValid && pass && !bestPass) ||
			(valid == bestValid && pass == bestPass && hasPrior && minPrior > bestMinPrior) ||
			(valid == bestValid && pass == bestPass && (!hasPrior || minPrior == bestMinPrior) && motherDist > bestMother) {
			bestPos = pos
			bestValid = valid
			bestPass = pass
			bestMinPrior = minPrior
			bestMother = motherDist
		}
	}
	return candidates[bestPos].index
}
