// Package repository 定义领域仓储接口（只定义，不实现）。
// 实现在 internal/infrastructure/repository，由应用层依赖注入。
package repository

import (
	"context"

	"k8s-mcp/internal/domain/entity"
	"k8s-mcp/internal/domain/vo"

	v1 "k8s.io/api/core/v1"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	"k8s.io/apimachinery/pkg/types"
	applycorev1 "k8s.io/client-go/applyconfigurations/core/v1"
)

// PodRepo Pod 仓储接口。
type PodRepo interface {
	// List 按 ns / 标签选择器列出 Pod；ns 为空表示所有命名空间。
	List(ctx context.Context, ns string, labelSelector string, limit int) ([]entity.Pod, error)
	// Get 精确获取单个 Pod；不存在返回 domainerrors.ErrNotFound。
	Get(ctx context.Context, ns, name string) (*entity.Pod, error)
	// GetLogs 获取容器日志（行数/字节受 vo.LogQuery 钳制）。
	GetLogs(ctx context.Context, ns, name string, q vo.LogQuery) (*entity.PodLog, error)
	// GetYAML 获取 Pod 的 YAML（已脱敏）。
	GetYAML(ctx context.Context, ns, name string) (string, error)
}

// DeploymentRepo Deployment 仓储接口（读 + 受控变更）。
type DeploymentRepo interface {
	List(ctx context.Context, ns string, labelSelector string, limit int) ([]entity.Deployment, error)
	Get(ctx context.Context, ns, name string) (*entity.Deployment, error)
	GetYAML(ctx context.Context, ns, name string) (string, error)

	// Restart 通过打 restartedAt 注解触发滚动重启（不用 delete，走 k8s 原生安全路径）。
	Restart(ctx context.Context, ns, name string) error
	// Scale 扩缩副本（副本值已在领域层校验过上下限）。
	Scale(ctx context.Context, ns, name string, replicas vo.ReplicaCount) error
	// PatchImage 更新指定容器的镜像（镜像已通过白名单校验）。
	PatchImage(ctx context.Context, ns, name, container string, image vo.ImageRef) error
}

// ClusterRepo 集群基础对象仓储接口（Namespace / Service / Event）。
// Namespace 变更方法直接透传 client-go 原生签名；安全校验收口在应用层 + 领域层。
type ClusterRepo interface {
	ListNamespaces(ctx context.Context) ([]entity.NamespaceInfo, error)

	// Namespace 变更组。
	NamespaceCreate(ctx context.Context, namespace *v1.Namespace, opts metav1.CreateOptions) (*v1.Namespace, error)
	NamespaceUpdate(ctx context.Context, namespace *v1.Namespace, opts metav1.UpdateOptions) (*v1.Namespace, error)
	NamespaceUpdateStatus(ctx context.Context, namespace *v1.Namespace, opts metav1.UpdateOptions) (*v1.Namespace, error)
	NamespaceDelete(ctx context.Context, name string, opts metav1.DeleteOptions) error
	NamespacePatch(ctx context.Context, name string, pt types.PatchType, data []byte, opts metav1.PatchOptions, subresources ...string) (*v1.Namespace, error)
	// NamespaceApply Server-Side Apply；ApplyStatus 必须保证配置里带 status 字段，
	// 否则 apiserver 报 "must provide a value for field 'status'"。
	NamespaceApply(ctx context.Context, namespace *applycorev1.NamespaceApplyConfiguration, opts metav1.ApplyOptions) (*v1.Namespace, error)
	NamespaceApplyStatus(ctx context.Context, namespace *applycorev1.NamespaceApplyConfiguration, opts metav1.ApplyOptions) (*v1.Namespace, error)

	// Service / Event 查询组。
	ListServices(ctx context.Context, ns string, limit int) ([]entity.Service, error)
	GetService(ctx context.Context, ns, name string) (*entity.Service, error)
	GetServiceYAML(ctx context.Context, ns, name string) (string, error)
	// ListEvents 按 ns + 可选对象过滤事件；ns 为空表示所有命名空间。
	ListEvents(ctx context.Context, ns, objectName string, limit int) ([]entity.Event, error)
}
