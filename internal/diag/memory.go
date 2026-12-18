package diag

import (
	"runtime"
	"runtime/metrics"
)

// MemoryStats 区分存活的 Go 对象、运行时驻留内存与原生进程计数。
// 使用无锁 runtime/metrics 读取，避免 runtime.ReadMemStats 引发全进程 STW 暂停。
type MemoryStats struct {
	HeapAllocBytes    uint64  `json:"heapAllocBytes"`
	HeapInuseBytes    uint64  `json:"heapInuseBytes"`
	HeapIdleBytes     uint64  `json:"heapIdleBytes"`
	HeapReleasedBytes uint64  `json:"heapReleasedBytes"`
	RuntimeUsedBytes  uint64  `json:"runtimeUsedBytes"`
	TotalAllocBytes   uint64  `json:"totalAllocBytes"`
	GCCount           uint32  `json:"gcCount"`
	GCCPUFraction     float64 `json:"gcCPUFraction"`
	Goroutines        int     `json:"goroutines"`
	// PrivateBytes is the process commit charge, not its private working set.
	PrivateBytes uint64 `json:"privateBytes,omitempty"`
	// WorkingSetBytes includes both private and shareable resident pages.
	WorkingSetBytes uint64 `json:"workingSetBytes,omitempty"`
	// PrivateWorkingSetBytes matches the Memory column in Task Manager.
	PrivateWorkingSetBytes uint64 `json:"privateWorkingSetBytes,omitempty"`
}

func ReadMemory() MemoryStats {
	samples := []metrics.Sample{
		{Name: "/memory/classes/heap/objects:bytes"},
		{Name: "/memory/classes/heap/unused:bytes"},
		{Name: "/memory/classes/heap/free:bytes"},
		{Name: "/memory/classes/heap/released:bytes"},
		{Name: "/memory/classes/total:bytes"},
		{Name: "/gc/heap/allocs:bytes"},
		{Name: "/gc/cycles/total:gc-cycles"},
		{Name: "/cpu/classes/gc/total:cpu-seconds"},
		{Name: "/cpu/classes/total:cpu-seconds"},
	}
	metrics.Read(samples)

	metricUint := func(idx int) uint64 {
		if samples[idx].Value.Kind() == metrics.KindUint64 {
			return samples[idx].Value.Uint64()
		}
		return 0
	}
	metricFloat := func(idx int) float64 {
		if samples[idx].Value.Kind() == metrics.KindFloat64 {
			return samples[idx].Value.Float64()
		}
		return 0
	}

	heapObjects := metricUint(0)
	heapUnused := metricUint(1)
	heapFree := metricUint(2)
	heapReleased := metricUint(3)
	totalSys := metricUint(4)
	totalAlloc := metricUint(5)
	gcCycles := metricUint(6)
	gcCPU := metricFloat(7)
	totalCPU := metricFloat(8)

	var gcFraction float64
	if totalCPU > 0 && gcCPU >= 0 {
		gcFraction = gcCPU / totalCPU
	}
	var runtimeUsed uint64
	if totalSys >= heapReleased {
		runtimeUsed = totalSys - heapReleased
	}

	private, workingSet, privateWorkingSet := processMemory()
	return MemoryStats{
		HeapAllocBytes: heapObjects, HeapInuseBytes: heapObjects + heapUnused,
		HeapIdleBytes: heapFree + heapReleased, HeapReleasedBytes: heapReleased,
		RuntimeUsedBytes: runtimeUsed, TotalAllocBytes: totalAlloc,
		GCCount: uint32(gcCycles), GCCPUFraction: gcFraction,
		Goroutines: runtime.NumGoroutine(), PrivateBytes: private,
		WorkingSetBytes: workingSet, PrivateWorkingSetBytes: privateWorkingSet,
	}
}
