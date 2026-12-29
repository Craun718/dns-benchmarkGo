//go:build !release

package res

import (
	"os"
	"path/filepath"
	"runtime"

	"github.com/oschwald/geoip2-golang"
)

func assetPath(name string) string {
	if _, file, _, ok := runtime.Caller(0); ok {
		candidate := filepath.Join(filepath.Dir(file), name)
		if _, err := os.Stat(candidate); err == nil {
			return candidate
		}
	}
	return filepath.Join("res", name)
}

// GetGeoData 打开并返回GeoIP2数据库读取器
func GetGeoData() (*geoip2.Reader, error) {
	return geoip2.Open(assetPath("Country.mmdb"))
}

// GetSampleServersData 读取并返回示例DNS服务器列表的内容
func GetSampleServersData() ([]byte, error) {
	return os.ReadFile(assetPath("providers.txt"))
}

// GetDomainsData 读取并返回域名数据的内容
func GetDomainsData() ([]byte, error) {
	return os.ReadFile(assetPath("domains.txt"))
}
