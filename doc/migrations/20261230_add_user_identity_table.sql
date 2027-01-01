-- ============================================================
-- 新增用户对外展示身份表 user_identity（与 user 一对多，最多 3 条）
-- 适用：MySQL 8.0（InnoDB / utf8mb4）
-- 说明：
--   1. 每个用户最多保存 3 条展示身份（应用层校验），对外展示按 sort 升序取前 3 条；
--   2. 每条身份二选一：来源于角色（role_id 非空，展示文本取 role.name，角色改名自动同步）
--      或自定义头衔（identity 非空，由有 user:update-identity 权限的管理员填写）；
--   3. 用户未选任何身份时，回退为“所有启用角色名按 role.sort, role.id 排序取前 3 个”；
--   4. 把旧 user.identity 的单值自定义身份迁成自定义头衔（role_id = NULL, sort = 1）；
--   5. 暂不删除 user.identity，等后端切换上线后再执行第二步清理（见文件末尾注释）。
-- 执行方式：
--   mysql -u root -p blog_db < doc/migrations/20261230_add_user_identity_table.sql
-- ============================================================

DROP TABLE IF EXISTS `user_identity`;

CREATE TABLE `user_identity`
(
    `id`       BIGINT UNSIGNED NOT NULL AUTO_INCREMENT COMMENT '主键ID',
    `user_id`  BIGINT          NOT NULL COMMENT '用户ID，关联 user.id',
    `role_id`  BIGINT          DEFAULT NULL COMMENT '来源角色ID，关联 role.id；为 NULL 表示自定义头衔',
    `identity` VARCHAR(32)     DEFAULT NULL COMMENT '自定义头衔文本（最多 20 字）；来源于角色时为 NULL，展示时取 role.name',
    `sort`     INT             NOT NULL DEFAULT 0 COMMENT '展示顺序，1~3，越小越靠前',
    PRIMARY KEY (`id`),
    UNIQUE KEY `uk_user_role` (`user_id`, `role_id`),
    UNIQUE KEY `uk_user_identity` (`user_id`, `identity`),
    KEY `idx_user_sort` (`user_id`, `sort`),
    CONSTRAINT `chk_user_identity_source` CHECK ((`role_id` IS NULL) <> (`identity` IS NULL))
) ENGINE = InnoDB DEFAULT CHARSET = utf8mb4 COLLATE = utf8mb4_0900_ai_ci COMMENT = '用户对外展示身份表（与 user 一对多，最多 3 条；仅展示不参与鉴权）';

-- 搬迁已有的单值自定义身份；空串不搬，保持“未选时回退为启用角色名列表”的语义
INSERT IGNORE INTO `user_identity` (`user_id`, `identity`, `sort`)
SELECT `id`, TRIM(`identity`), 1
FROM `user`
WHERE TRIM(`identity`) <> '';

-- 校验：应搬出与 user.identity 非空用户数相同的行数
SELECT (SELECT COUNT(*) FROM `user` WHERE TRIM(`identity`) <> '')        AS old_identity_rows,
       (SELECT COUNT(*) FROM `user_identity` WHERE `role_id` IS NULL)    AS custom_identity_rows;

-- 第二步（等新代码上线、确认不再读写 user.identity 后再执行）：
-- ALTER TABLE `user` DROP COLUMN `identity`;
