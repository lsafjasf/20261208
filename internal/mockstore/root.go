package mockstore

import (
	"io/fs"
	"os"
)

// openRoot 用 Go 1.24 的 os.Root 把 mock 数据读取限制在数据目录内，
// 防止标注文件名被构造成逃逸路径。
func openRoot(dir string) (fs.FS, error) {
	root, err := os.OpenRoot(dir)
	if err != nil {
		return nil, err
	}
	return root.FS(), nil
}
