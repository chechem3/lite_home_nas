package fsx

// Usage 是共享目录所在分区的空间使用情况（字节）。
type Usage struct {
	Available bool   `json:"available"` // 这台机器上能不能查
	Total     uint64 `json:"total"`
	Used      uint64 `json:"used"`
	Free      uint64 `json:"free"` // 普通用户还能用多少
}
