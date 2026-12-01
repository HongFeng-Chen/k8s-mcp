package tools

import (
	"context"
	"fmt"
	"strings"

	"github.com/modelcontextprotocol/go-sdk/mcp"

	"k8s-mcp/internal/application"
	"k8s-mcp/internal/application/dto"
)

// ---------- create_namespace（受控变更） ----------

type CreateNamespaceTool struct{ uc *application.ClusterUsecase }

func NewCreateNamespaceTool(uc *application.ClusterUsecase) *CreateNamespaceTool {
	return &CreateNamespaceTool{uc: uc}
}

func (t *CreateNamespaceTool) Definition() mcp.Tool {
	return mcp.Tool{
		Name: "create_namespace",
		Description: "创建命名空间，可附带 labels/annotations。属于受控变更：" +
			"系统命名空间黑名单内的名称（kube-system 等）禁止创建，受全局只读模式限制，且会记审计。",
		InputSchema: map[string]any{
			"type": "object",
			"properties": map[string]any{
				"name":        map[string]any{"type": "string", "description": "新命名空间名称（DNS-1123 label：小写字母/数字/中划线）"},
				"labels":      map[string]any{"type": "object", "description": "可选，metadata.labels，键值对"},
				"annotations": map[string]any{"type": "object", "description": "可选，metadata.annotations，键值对"},
			},
			"required": []string{"name"},
		},
	}
}

func (t *CreateNamespaceTool) Handler(ctx context.Context, req *mcp.CallToolRequest) (*mcp.CallToolResult, error) {
	in, err := Decode[dto.CreateNamespaceInput](req)
	if err != nil {
		return Fail(err), nil
	}
	ns, err := t.uc.CreateNamespace(ctx, *in)
	if err != nil {
		return Fail(err), nil
	}
	return Text(fmt.Sprintf("已创建命名空间：%s（status=%s）。可用 list_namespaces 确认。", ns.Name, ns.Status.Phase)), nil
}

// ---------- patch_namespace（受控变更） ----------

type PatchNamespaceTool struct{ uc *application.ClusterUsecase }

func NewPatchNamespaceTool(uc *application.ClusterUsecase) *PatchNamespaceTool {
	return &PatchNamespaceTool{uc: uc}
}

func (t *PatchNamespaceTool) Definition() mcp.Tool {
	return mcp.Tool{
		Name: "patch_namespace",
		Description: "更新命名空间的 labels / annotations（merge patch：只更新给出的键，未提及的键不受影响）。" +
			"属于受控变更：系统命名空间黑名单禁改，受全局只读模式限制，且会记审计。至少提供 labels 或 annotations 之一。",
		InputSchema: map[string]any{
			"type": "object",
			"properties": map[string]any{
				"name":        map[string]any{"type": "string", "description": "目标命名空间名称（系统命名空间被禁止）"},
				"labels":      map[string]any{"type": "object", "description": "可选，要新增/更新的 metadata.labels"},
				"annotations": map[string]any{"type": "object", "description": "可选，要新增/更新的 metadata.annotations"},
			},
			"required": []string{"name"},
		},
	}
}

func (t *PatchNamespaceTool) Handler(ctx context.Context, req *mcp.CallToolRequest) (*mcp.CallToolResult, error) {
	in, err := Decode[dto.PatchNamespaceInput](req)
	if err != nil {
		return Fail(err), nil
	}
	ns, err := t.uc.PatchNamespace(ctx, *in)
	if err != nil {
		return Fail(err), nil
	}
	var b strings.Builder
	fmt.Fprintf(&b, "已更新命名空间：%s\n", ns.Name)
	if len(ns.Labels) > 0 {
		fmt.Fprintf(&b, "labels: %v\n", ns.Labels)
	}
	return Text(b.String()), nil
}
