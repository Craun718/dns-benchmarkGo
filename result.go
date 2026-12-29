package benchmark

import (
	"encoding/json"
	"fmt"
	"os"

	"github.com/NtskwK/dns-benchmarkGo/utils"
)

func ReadResult(path string) (string, error) {
	data, err := os.ReadFile(path)
	if err != nil {
		return "", fmt.Errorf("无法读取结果文件 %q: %w", path, err)
	}
	if err := ValidateResult(data, path); err != nil {
		return "", err
	}
	return string(data), nil
}

func ValidateResult(data []byte, path string) error {
	var results map[string]*utils.JsonResult
	if err := json.Unmarshal(data, &results); err != nil {
		return fmt.Errorf("结果文件 %q 的 JSON 无效: %w", path, err)
	}
	if results == nil {
		return fmt.Errorf("结果文件 %q 必须包含以服务器地址为键的 JSON 对象", path)
	}
	for server, result := range results {
		if result == nil {
			return fmt.Errorf("结果文件 %q 中服务器 %q 的结果必须是 JSON 对象", path, server)
		}
	}
	return nil
}
