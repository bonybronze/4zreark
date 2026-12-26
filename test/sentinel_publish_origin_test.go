package test

import (
	"context"
	"os"
	"testing"
	"time"

	"github.com/c1ayooo/4zreark/oid"
	"github.com/c1ayooo/4zreark/repo"
	"github.com/c1ayooo/4zreark/service"
)

// 哨兵 verified 产物发布进 PoC 库（H7 回归）：PublishArtifact 写
// origin='sentinel'，而 pocs_origin_chk 的 CHECK 只允许 manual/intel/import
// 时整条链路必然 23505——migration_pocs_origin_sentinel.sql 放宽约束后，
// 发布应成功且 origin 正确落库。此用例守住「迁移与写入口径不再脱节」。
func TestSentinelPublishArtifactOrigin(t *testing.T) {
	if os.Getenv("ZRE_PG_PASSWORD") == "" {
		t.Skip("跳过：未设置 ZRE_PG_PASSWORD")
	}
	r := openTestRepo(t)
	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
	defer cancel()
	store := repo.Default().Sentinel()

	ts := time.Now().Format("150405.000000")
	g := &repo.GitRepo{
		ID: oid.NewObjectID().Hex(), FullName: "probe/publish-" + ts,
		DefaultBranch: "main", Enabled: true,
	}
	if err := store.CreateRepo(ctx, g); err != nil {
		t.Fatalf("CreateRepo: %v", err)
	}
	t.Cleanup(func() {
		bg := context.Background()
		_, _ = r.Pool().Exec(bg, `delete from pocs where template_id = 'probe-sentinel-publish'`)
		_ = store.DeleteRepo(bg, g.ID) // 级联 commit/finding/artifact
	})

	commitID, _, err := store.InsertCommit(ctx, &repo.GitCommit{
		RepoID: g.ID, SHA: "probe" + ts + "0000000000000000000000",
		AuthorName: "probe", CommittedAt: time.Now(),
		Subject: "probe commit", FilesChanged: 1, Additions: 1, Deletions: 0,
	})
	if err != nil {
		t.Fatalf("InsertCommit: %v", err)
	}
	findingID, err := store.CreateFinding(ctx, &repo.CommitFinding{
		CommitID: commitID, VulnClass: "probe", Severity: "high",
		Title: "probe finding", Detail: "probe",
	})
	if err != nil {
		t.Fatalf("CreateFinding: %v", err)
	}

	const tpl = `id: probe-sentinel-publish
info:
  name: probe sentinel publish
  severity: high
  tags: probe
http:
  - method: GET
    path:
      - '{{BaseURL}}/'
    matchers:
      - type: status
        status:
          - 200
`
	artID, err := store.InsertArtifact(ctx, &repo.CommitArtifact{
		FindingID: findingID, Kind: "nuclei", Title: "probe nuclei",
		Status: "verified", Content: tpl,
	})
	if err != nil {
		t.Fatalf("InsertArtifact: %v", err)
	}

	tmplID, err := service.PublishArtifact(ctx, artID)
	if err != nil {
		t.Fatalf("PublishArtifact（CHECK 未放宽时此处必 23505）: %v", err)
	}
	if tmplID != "probe-sentinel-publish" {
		t.Fatalf("templateID 不符: %q", tmplID)
	}

	var origin string
	if err := r.Pool().QueryRow(ctx,
		`select origin from pocs where template_id = $1`, tmplID).Scan(&origin); err != nil {
		t.Fatalf("发布产物未落到 pocs: %v", err)
	}
	if origin != "sentinel" {
		t.Fatalf("origin 应为 sentinel，实际 %q", origin)
	}

	// 发布的模板应能按 template_id 从 PoC 库读回（站点探活旁路的召回路径）。
	if _, err := repo.Default().Pocs().GetByTemplateID(ctx, tmplID); err != nil {
		t.Fatalf("GetByTemplateID: %v", err)
	}
}
