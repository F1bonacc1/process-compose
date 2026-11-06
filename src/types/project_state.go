package types

import "time"

type ProjectState struct {
	FileNames         []string      `json:"fileNames" validate:"required" extensions:"x-nullable"`
	UpTime            time.Duration `json:"upTime" validate:"required" swaggertype:"primitive,integer"`
	StartTime         time.Time     `json:"startTime" validate:"required"`
	ProcessNum        int           `json:"processNum" validate:"required"`
	RunningProcessNum int           `json:"runningProcessNum" validate:"required"`
	UserName          string        `json:"userName" validate:"required"`
	Version           string        `json:"version" validate:"required"`
	ProjectName       string        `json:"projectName" validate:"required"`
	MemoryState       *MemoryState  `json:"memoryState,omitempty"`
}

type MemoryState struct {
	Allocated      uint64 `json:"allocated" validate:"required"`
	TotalAllocated uint64 `json:"totalAllocated" validate:"required"`
	SystemMemory   uint64 `json:"systemMemory" validate:"required"`
	GcCycles       uint32 `json:"gcCycles" validate:"required"`
}
