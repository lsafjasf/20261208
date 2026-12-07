package groupdep

import (
	_ "embed"
	"fmt"
	"os"
)

//go:embed seeddata/mock.json
var seedMockJSON []byte

// SeedMock 把内置本地 mock 原样写入台账目录；已存在时拒绝覆盖，
// 保证重复 seed 不会冲掉已经发生的退选/处置台账。
func SeedMock(st *Store) (string, error) {
	if err := st.EnsureDir(); err != nil {
		return "", err
	}
	target := st.Path(fileMock)
	if _, err := os.Stat(target); err == nil {
		return "", fmt.Errorf("本地 mock 已存在：%s", target)
	} else if !os.IsNotExist(err) {
		return "", fmt.Errorf("检查 mock 文件失败: %w", err)
	}
	if err := os.WriteFile(target, seedMockJSON, 0o600); err != nil {
		return "", fmt.Errorf("写入 mock 失败: %w", err)
	}
	return target, nil
}

func (m *MockData) Member(id string) (*Member, bool) {
	for i := range m.Members {
		if m.Members[i].ID == id {
			return &m.Members[i], true
		}
	}
	return nil, false
}

func (m *MockData) Task(id string) (*Task, bool) {
	for i := range m.Tasks {
		if m.Tasks[i].ID == id {
			return &m.Tasks[i], true
		}
	}
	return nil, false
}

func (m *MockData) Note(id string) (*Note, bool) {
	for i := range m.Notes {
		if m.Notes[i].ID == id {
			return &m.Notes[i], true
		}
	}
	return nil, false
}

// Teachers 返回小组内全部教师（移交确认通知的知会对象）。
func (m *MockData) Teachers() []Member {
	var out []Member
	for _, mem := range m.Members {
		if mem.Role == "teacher" && mem.Status == "active" {
			out = append(out, mem)
		}
	}
	return out
}

// aclRole 返回某成员在笔记 ACL 中的角色，无授权返回空串。
func noteACLRole(n *Note, memberID string) string {
	for _, g := range n.ACL {
		if g.MemberID == memberID {
			return g.Role
		}
	}
	return ""
}

// roleRank 给出笔记角色的权限层级，用于 edit/comment 等写动作判定。
func roleRank(role string) int {
	switch role {
	case "read":
		return 1
	case "edit":
		return 2
	case "admin":
		return 3
	default:
		return 0
	}
}
