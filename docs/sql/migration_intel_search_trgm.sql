-- 情报关键字检索补齐 trgm 索引。
--
-- 背景：vuln_intel 的关键字检索是 ILIKE 三列（title/description/cve，见
-- repo/intel_repo.go intelListFilter），此前只有 title 有 trgm 索引
--（migration_vuln_intel_source_name.sql）——description 与 cve 的模糊匹配
-- 在 45 万实体上仍是全表扫描，检索约 3.5 秒的大头。
-- cve 是精确编号检索的形态，用 trgm 覆盖「拿半截编号查」的用法；
-- description 是宽文本，trgm gin 索引体积可观但检索收益远大于成本。
-- pg_trgm 已在 migration_assets_p0.sql 安装。
CREATE INDEX IF NOT EXISTS intel_description_trgm_idx
    ON vuln_intel USING gin (description gin_trgm_ops);

CREATE INDEX IF NOT EXISTS intel_cve_trgm_idx
    ON vuln_intel USING gin (cve gin_trgm_ops);
