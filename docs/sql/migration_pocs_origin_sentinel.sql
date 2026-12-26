-- 放宽 pocs.origin 的 CHECK：允许 'sentinel'。
--
-- 背景（AGENTS §7.3-5 / 本次审阅 H7）：service/sentinel_finding.go 的
-- PublishArtifact 把哨兵 verified 的 nuclei 产物发布进 PoC 库时写
-- origin='sentinel'（列表页据此筛「由代码审计发现发布」的模板），但
-- schema_init.sql 的 CHECK 只允许 manual/intel/import——每次发布必然
-- 23505 CHECK 违规，功能自上线起即损坏。
--
-- 幂等：DROP IF EXISTS + DO 块守卫重建（CHECK 约束不支持 ALTER，重命名法
-- 在老库/新库两形态下也不统一，直接按 conname 判断）。
ALTER TABLE pocs DROP CONSTRAINT IF EXISTS pocs_origin_chk;
DO $$ BEGIN
    IF NOT EXISTS (SELECT 1 FROM pg_constraint WHERE conname = 'pocs_origin_chk') THEN
        ALTER TABLE pocs
            ADD CONSTRAINT pocs_origin_chk
            CHECK (origin IN ('manual','intel','import','sentinel'));
    END IF;
END $$;

-- 存量库自检：若有历史脏值（理论上不可能写入成功，防御性清点），不删数据、
-- 只报出违反新约束的行名，让人工处理。
DO $$
DECLARE
    bad int;
BEGIN
    SELECT count(*) INTO bad FROM pocs
     WHERE origin NOT IN ('manual','intel','import','sentinel');
    IF bad > 0 THEN
        RAISE WARNING 'pocs 存在 % 行 origin 不在合法集合内（manual/intel/import/sentinel），请人工核对', bad;
    END IF;
END $$;
