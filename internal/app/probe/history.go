package probe

import "github.com/sbgayhub/vray/internal/store"

// SetOnHistory 注册一轮探测结束后的延迟历史落盘回调。
func (p *Runner) SetOnHistory(fn func(map[string][]int64)) {
	p.mu.Lock()
	p.onHistory = fn
	p.mu.Unlock()
}

// SeedHistory 从持久存储注入初始延迟历史，不覆盖当前会话中已产生的新样本。
func (p *Runner) SeedHistory(initial map[string][]int64) {
	if len(initial) == 0 {
		return
	}
	p.mu.Lock()
	defer p.mu.Unlock()
	if p.history == nil {
		p.history = make(map[string][]int64, len(initial))
	}
	for id, samples := range initial {
		if len(samples) == 0 || len(p.history[id]) > 0 {
			continue
		}
		if len(samples) > store.MaxLatencyHistory {
			samples = samples[len(samples)-store.MaxLatencyHistory:]
		}
		p.history[id] = append([]int64(nil), samples...)
		if p.results[id].State == Idle {
			last := samples[len(samples)-1]
			if last >= 0 {
				p.results[id] = Latency{State: OK, MS: last}
			} else {
				p.results[id] = Latency{State: Failed, Error: "上次测速超时"}
			}
		}
	}
}

// PruneHistory 清理已删除节点对应的内存延迟历史与当前测速结果。
func (p *Runner) PruneHistory(valid map[string]bool) {
	p.mu.Lock()
	defer p.mu.Unlock()
	for id := range p.history {
		if !valid[id] {
			delete(p.history, id)
		}
	}
	for id := range p.results {
		if !valid[id] {
			delete(p.results, id)
		}
	}
}

// HistoryOf 返回单个节点最近最多 12 次延迟样本（>=0 为毫秒，<0 为超时/失败）。
func (p *Runner) HistoryOf(id string) []int64 {
	p.mu.Lock()
	defer p.mu.Unlock()
	src := p.history[id]
	if len(src) == 0 {
		return nil
	}
	return append([]int64(nil), src...)
}

// History 返回全部节点最近延迟样本的深拷贝。
func (p *Runner) History() map[string][]int64 {
	p.mu.Lock()
	defer p.mu.Unlock()
	if len(p.history) == 0 {
		return nil
	}
	out := make(map[string][]int64, len(p.history))
	for id, samples := range p.history {
		if len(samples) > 0 {
			out[id] = append([]int64(nil), samples...)
		}
	}
	return out
}

// OverwriteHistoryForTest 仅供预览与测试覆盖指定节点的延迟历史样本。
func (p *Runner) OverwriteHistoryForTest(data map[string][]int64) {
	p.mu.Lock()
	defer p.mu.Unlock()
	if p.history == nil {
		p.history = map[string][]int64{}
	}
	for id, samples := range data {
		if len(samples) > store.MaxLatencyHistory {
			samples = samples[len(samples)-store.MaxLatencyHistory:]
		}
		p.history[id] = append([]int64(nil), samples...)
		if len(samples) > 0 {
			last := samples[len(samples)-1]
			if last >= 0 {
				p.results[id] = Latency{State: OK, MS: last}
			} else {
				p.results[id] = Latency{State: Failed, Error: "上次测速超时"}
			}
		}
	}
}
