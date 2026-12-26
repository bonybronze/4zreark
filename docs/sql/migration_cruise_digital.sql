-- 巡航数字资产会话配置落库。
-- 背景：models.CruiseTask.Digital 一直存在于内存与 API，但 cruise_tasks 表没有
-- 对应列——仓储 Create 不写、UpdateFields 白名单静默丢弃 update["digital"]，
-- 重启后数字资产/企业深度巡航拿到的是零值配置，凭据从未生效。
-- password/cookie 由仓储层经 secretbox 信封加密（enc:v1: 前缀）后写入该列；
-- API 输出统一掩码，更新时星号串保住真值。
ALTER TABLE cruise_tasks ADD COLUMN IF NOT EXISTS digital jsonb NOT NULL DEFAULT '{}'::jsonb;
