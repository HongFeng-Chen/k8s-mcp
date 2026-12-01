package application

import (
	"context"
	"encoding/json"
	"fmt"
	"time"

	"k8s-mcp/internal/application/dto"
	"k8s-mcp/internal/domain/entity"
	domainerrors "k8s-mcp/internal/domain/errors"
	"k8s-mcp/internal/domain/repository"
	"k8s-mcp/internal/domain/service"
	"k8s-mcp/internal/domain/vo"

	corev1 "k8s.io/api/core/v1"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	"k8s.io/apimachinery/pkg/types"
	applycorev1 "k8s.io/client-go/applyconfigurations/core/v1"
)

// ClusterUsecase Namespace / Service / Event 用例。
// 读操作默认放行；Namespace 变更走完整三层校验链路（风险准入 -> 黑名单/白名单 -> 仓储）+ 审计。
type ClusterUsecase struct {
	cluster  repository.ClusterRepo
	risk     *service.RiskControlService
	perm     *service.ResourcePermissionService
	readOnly bool
	limits   LogLimits
	auditFn  AuditFunc
}

// NewClusterUsecase wire Provider。
func NewClusterUsecase(
	cluster repository.ClusterRepo,
	risk *service.RiskControlService,
	perm *service.ResourcePermissionService,
	readOnly bool,
	limits LogLimits,
	auditFn AuditFunc,
) *ClusterUsecase {
	return &ClusterUsecase{
		cluster: cluster, risk: risk, perm: perm,
		readOnly: readOnly, limits: limits, auditFn: auditFn,
	}
}

// ListNamespaces 列出命名空间。
func (uc *ClusterUsecase) ListNamespaces(ctx context.Context) ([]entity.NamespaceInfo, error) {
	start := time.Now()
	out, err := uc.cluster.ListNamespaces(ctx)
	auditRecord(uc.auditFn, ctx, "list_namespaces", nil, start, err)
	return out, err
}

// CreateNamespace 创建命名空间（受控变更，warning 级）。
func (uc *ClusterUsecase) CreateNamespace(ctx context.Context, in dto.CreateNamespaceInput) (*corev1.Namespace, error) {
	start := time.Now()
	out, err := uc.createNamespace(ctx, in)
	auditRecord(uc.auditFn, ctx, "create_namespace", in, start, err)
	return out, err
}

func (uc *ClusterUsecase) createNamespace(ctx context.Context, in dto.CreateNamespaceInput) (*corev1.Namespace, error) {
	name, err := vo.NewNamespace(in.Name)
	if err != nil {
		return nil, err
	}
	// 1) 领域层：风险准入（warning 级 -> 要求关闭只读模式）
	if err := uc.risk.Authorize(service.OpCreateNamespace, uc.readOnly); err != nil {
		return nil, err
	}
	// 2) 领域层：资源类型白名单 + 命名空间黑名单（禁止重建/伪装系统命名空间）
	if err := uc.perm.EnsureResourceAllowed(entity.KindNamespace); err != nil {
		return nil, err
	}
	if err := uc.perm.EnsureNamespaceAllowed(name); err != nil {
		return nil, err
	}
	// 3) 仓储：原生 Create
	obj := &corev1.Namespace{
		ObjectMeta: metav1.ObjectMeta{Name: name.String(), Labels: in.Labels, Annotations: in.Annotations},
	}
	return uc.cluster.NamespaceCreate(ctx, obj, metav1.CreateOptions{})
}

// PatchNamespace 更新命名空间 labels/annotations（受控变更，warning 级，merge patch）。
func (uc *ClusterUsecase) PatchNamespace(ctx context.Context, in dto.PatchNamespaceInput) (*corev1.Namespace, error) {
	start := time.Now()
	out, err := uc.patchNamespace(ctx, in)
	auditRecord(uc.auditFn, ctx, "patch_namespace", in, start, err)
	return out, err
}

func (uc *ClusterUsecase) patchNamespace(ctx context.Context, in dto.PatchNamespaceInput) (*corev1.Namespace, error) {
	name, err := vo.NewNamespace(in.Name)
	if err != nil {
		return nil, err
	}
	if err := uc.risk.Authorize(service.OpPatchNamespace, uc.readOnly); err != nil {
		return nil, err
	}
	if err := uc.perm.EnsureResourceAllowed(entity.KindNamespace); err != nil {
		return nil, err
	}
	if err := uc.perm.EnsureNamespaceAllowed(name); err != nil {
		return nil, err
	}
	if len(in.Labels) == 0 && len(in.Annotations) == 0 {
		return nil, fmt.Errorf("%w: at least one of labels/annotations is required", domainerrors.ErrInvalidArgument)
	}
	meta := map[string]any{}
	if len(in.Labels) > 0 {
		meta["labels"] = in.Labels
	}
	if len(in.Annotations) > 0 {
		meta["annotations"] = in.Annotations
	}
	data, err := json.Marshal(map[string]any{"metadata": meta})
	if err != nil {
		return nil, err
	}
	return uc.cluster.NamespacePatch(ctx, name.String(), types.MergePatchType, data, metav1.PatchOptions{})
}

// NamespaceUpdate 整对象更新命名空间（受控变更，warning 级；供内部/后续工具使用）。
func (uc *ClusterUsecase) NamespaceUpdate(ctx context.Context, namespace *corev1.Namespace, opts metav1.UpdateOptions) (*corev1.Namespace, error) {
	start := time.Now()
	out, err := uc.namespaceUpdate(ctx, namespace, opts)
	auditRecord(uc.auditFn, ctx, "update_namespace", map[string]any{"name": namespace.GetName()}, start, err)
	return out, err
}

func (uc *ClusterUsecase) namespaceUpdate(ctx context.Context, namespace *corev1.Namespace, opts metav1.UpdateOptions) (*corev1.Namespace, error) {
	name, err := vo.NewNamespace(namespace.GetName())
	if err != nil {
		return nil, err
	}
	if err := uc.risk.Authorize(service.OpUpdateNamespace, uc.readOnly); err != nil {
		return nil, err
	}
	if err := uc.perm.EnsureResourceAllowed(entity.KindNamespace); err != nil {
		return nil, err
	}
	if err := uc.perm.EnsureNamespaceAllowed(name); err != nil {
		return nil, err
	}
	return uc.cluster.NamespaceUpdate(ctx, namespace, opts)
}

// NamespaceUpdateStatus 更新命名空间状态（受控变更，warning 级）。
func (uc *ClusterUsecase) NamespaceUpdateStatus(ctx context.Context, namespace *corev1.Namespace, opts metav1.UpdateOptions) (*corev1.Namespace, error) {
	start := time.Now()
	out, err := uc.namespaceUpdateStatus(ctx, namespace, opts)
	auditRecord(uc.auditFn, ctx, "update_namespace_status", map[string]any{"name": namespace.GetName()}, start, err)
	return out, err
}

func (uc *ClusterUsecase) namespaceUpdateStatus(ctx context.Context, namespace *corev1.Namespace, opts metav1.UpdateOptions) (*corev1.Namespace, error) {
	name, err := vo.NewNamespace(namespace.GetName())
	if err != nil {
		return nil, err
	}
	if err := uc.risk.Authorize(service.OpUpdateNamespace, uc.readOnly); err != nil {
		return nil, err
	}
	if err := uc.perm.EnsureResourceAllowed(entity.KindNamespace); err != nil {
		return nil, err
	}
	if err := uc.perm.EnsureNamespaceAllowed(name); err != nil {
		return nil, err
	}
	return uc.cluster.NamespaceUpdateStatus(ctx, namespace, opts)
}

// NamespaceDelete 删除命名空间（高危：级联删除其中全部资源）。
// 领域层 RiskControlService 判定为 high -> 无审批流时直接拒绝；保留方法以接入未来审批流。
func (uc *ClusterUsecase) NamespaceDelete(ctx context.Context, name string, opts metav1.DeleteOptions) error {
	start := time.Now()
	err := uc.namespaceDelete(ctx, name, opts)
	auditRecord(uc.auditFn, ctx, "delete_namespace", map[string]any{"name": name}, start, err)
	return err
}

func (uc *ClusterUsecase) namespaceDelete(ctx context.Context, name string, opts metav1.DeleteOptions) error {
	ns, err := vo.NewNamespace(name)
	if err != nil {
		return err
	}
	if err := uc.risk.Authorize(service.OpDeleteNamespace, uc.readOnly); err != nil {
		return err
	}
	if err := uc.perm.EnsureResourceAllowed(entity.KindNamespace); err != nil {
		return err
	}
	if err := uc.perm.EnsureNamespaceAllowed(ns); err != nil {
		return err
	}
	return uc.cluster.NamespaceDelete(ctx, ns.String(), opts)
}

// NamespaceApply Server-Side Apply 创建/更新命名空间（受控变更，warning 级）。
func (uc *ClusterUsecase) NamespaceApply(ctx context.Context, namespace *applycorev1.NamespaceApplyConfiguration, opts metav1.ApplyOptions) (*corev1.Namespace, error) {
	start := time.Now()
	out, err := uc.namespaceApply(ctx, namespace, opts)
	auditRecord(uc.auditFn, ctx, "apply_namespace", map[string]any{"name": applyNamespaceName(namespace)}, start, err)
	return out, err
}

func (uc *ClusterUsecase) namespaceApply(ctx context.Context, namespace *applycorev1.NamespaceApplyConfiguration, opts metav1.ApplyOptions) (*corev1.Namespace, error) {
	name, err := vo.NewNamespace(applyNamespaceName(namespace))
	if err != nil {
		return nil, err
	}
	if err := uc.risk.Authorize(service.OpApplyNamespace, uc.readOnly); err != nil {
		return nil, err
	}
	if err := uc.perm.EnsureResourceAllowed(entity.KindNamespace); err != nil {
		return nil, err
	}
	if err := uc.perm.EnsureNamespaceAllowed(name); err != nil {
		return nil, err
	}
	return uc.cluster.NamespaceApply(ctx, namespace, opts)
}

// NamespaceApplyStatus Server-Side Apply 更新命名空间状态（配置必须含 status 字段）。
func (uc *ClusterUsecase) NamespaceApplyStatus(ctx context.Context, namespace *applycorev1.NamespaceApplyConfiguration, opts metav1.ApplyOptions) (*corev1.Namespace, error) {
	start := time.Now()
	out, err := uc.namespaceApplyStatus(ctx, namespace, opts)
	auditRecord(uc.auditFn, ctx, "apply_namespace_status", map[string]any{"name": applyNamespaceName(namespace)}, start, err)
	return out, err
}

func (uc *ClusterUsecase) namespaceApplyStatus(ctx context.Context, namespace *applycorev1.NamespaceApplyConfiguration, opts metav1.ApplyOptions) (*corev1.Namespace, error) {
	name, err := vo.NewNamespace(applyNamespaceName(namespace))
	if err != nil {
		return nil, err
	}
	if err := uc.risk.Authorize(service.OpApplyNamespace, uc.readOnly); err != nil {
		return nil, err
	}
	if err := uc.perm.EnsureResourceAllowed(entity.KindNamespace); err != nil {
		return nil, err
	}
	if err := uc.perm.EnsureNamespaceAllowed(name); err != nil {
		return nil, err
	}
	return uc.cluster.NamespaceApplyStatus(ctx, namespace, opts)
}

// ListServices 列出 Service。
func (uc *ClusterUsecase) ListServices(ctx context.Context, in dto.ListServicesInput) ([]entity.Service, error) {
	start := time.Now()
	out, err := uc.listServices(ctx, in)
	auditRecord(uc.auditFn, ctx, "list_services", in, start, err)
	return out, err
}

func (uc *ClusterUsecase) listServices(ctx context.Context, in dto.ListServicesInput) ([]entity.Service, error) {
	if _, err := vo.NewNamespaceOrEmpty(in.Namespace); err != nil {
		return nil, err
	}
	return uc.cluster.ListServices(ctx, in.Namespace, uc.limits.ListLimit)
}

// GetEvents 查询事件（排查问题第一入口）。
func (uc *ClusterUsecase) GetEvents(ctx context.Context, in dto.GetEventsInput) ([]entity.Event, error) {
	start := time.Now()
	out, err := uc.getEvents(ctx, in)
	auditRecord(uc.auditFn, ctx, "get_events", in, start, err)
	return out, err
}

func (uc *ClusterUsecase) getEvents(ctx context.Context, in dto.GetEventsInput) ([]entity.Event, error) {
	if _, err := vo.NewNamespaceOrEmpty(in.Namespace); err != nil {
		return nil, err
	}
	if in.ObjectName != "" {
		if _, err := vo.NewResourceName(in.ObjectName); err != nil {
			return nil, err
		}
	}
	return uc.cluster.ListEvents(ctx, in.Namespace, in.ObjectName, uc.limits.ListLimit)
}

// GetServiceYAML 获取 Service YAML（脱敏）。
func (uc *ClusterUsecase) GetServiceYAML(ctx context.Context, in dto.GetDeploymentInput) (string, error) {
	start := time.Now()
	ns, name, err := parseNsName(in.Namespace, in.Name)
	if err != nil {
		auditRecord(uc.auditFn, ctx, "get_service_yaml", in, start, err)
		return "", err
	}
	out, err := uc.cluster.GetServiceYAML(ctx, ns.String(), name.String())
	auditRecord(uc.auditFn, ctx, "get_service_yaml", in, start, err)
	return out, err
}

// applyNamespaceName 从 Apply 配置中取出命名空间名（缺失 metadata.name 返回空串，由调用方 VO 校验拦截）。
func applyNamespaceName(namespace *applycorev1.NamespaceApplyConfiguration) string {
	if namespace == nil || namespace.ObjectMetaApplyConfiguration == nil || namespace.ObjectMetaApplyConfiguration.Name == nil {
		return ""
	}
	return *namespace.ObjectMetaApplyConfiguration.Name
}
