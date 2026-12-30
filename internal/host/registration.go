// 本文件（registration.go）：兼容包装 —— 项目注册文件实现已下沉到 internal/storage/projectstore。
//
// 保留 host 侧类型/函数名，避免 host/app/adapters 现有调用与测试改动；新代码应直接用 projectstore/projectcatalog。
//
// truss: v2.7.9-alpha

package host

import (
	"github.com/TimeOoout/truss/internal/services/projectcatalog"
	"github.com/TimeOoout/truss/internal/storage/projectstore"
)

type ProjectRegistration = projectstore.ProjectRegistration
type ProjectSummary = projectcatalog.ProjectSummary

var (
	ErrInvalidProjectID     = projectstore.ErrInvalidProjectID
	ErrProjectNotRegistered = projectstore.ErrProjectNotRegistered
	ErrProjectBusy          = projectstore.ErrProjectBusy
)

func ValidProjectID(id string) bool {
	return projectstore.ValidProjectID(id)
}

func ProjectRegistrationDir(dataDir, projectID string) string {
	return projectstore.ProjectRegistrationDir(dataDir, projectID)
}

func ReadProjectRegistration(dataDir, projectID string) (ProjectRegistration, bool) {
	return projectstore.ReadProjectRegistration(dataDir, projectID)
}

func ListProjectRegistrations(dataDir string) []ProjectRegistration {
	return projectstore.ListProjectRegistrations(dataDir)
}

func RemoveProjectRegistration(dataDir, projectID string) error {
	return projectstore.RemoveProjectRegistration(dataDir, projectID)
}
