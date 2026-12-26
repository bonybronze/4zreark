package service

import (
	"context"
	"errors"
	"log"
	"time"

	"github.com/c1ayooo/4zreark/models"
	"github.com/c1ayooo/4zreark/repo"

	"github.com/jackc/pgx/v5/pgconn"
)

const (
	// 节点心跳 10 分钟、任务 idle 30 分钟：服务重启/发布/编译期间不要误杀长任务。
	// 硬上限 12 小时，给爬虫慢但要求全量的任务留足窗口。
	staleNodeHeartbeat = 10 * time.Minute
	staleTaskIdle      = 30 * time.Minute
	staleTaskHard      = 12 * time.Hour
)

// StartStaleTaskReaper 定期回收「执行节点已离线」或「长时间无进展」的 running 任务。
// 不依赖人工改库：任务状态和 River job 一起收口，避免队列里留下 running 僵尸。
func StartStaleTaskReaper(ctx context.Context) {
	GoSafe("stale-task-reaper", func() {
		reapStaleTasks(ctx)
		ticker := time.NewTicker(time.Minute)
		defer ticker.Stop()
		for {
			select {
			case <-ctx.Done():
				return
			case <-ticker.C:
				reapStaleTasks(ctx)
			}
		}
	})
}

func reapStaleTasks(ctx context.Context) {
	// 终态任务遗留的 running/queued River job 一并清掉。
	if q := DefaultScanQueue(); q != nil {
		if n, err := q.CancelTerminal(ctx); err != nil {
			log.Printf("[StaleReaper] 清理终态任务队列失败: %v", err)
		} else if n > 0 {
			log.Printf("[StaleReaper] 清理终态任务 River job %d 个", n)
		}
	}

	svc := NewTaskService()
	store, _, err := svc.stores()
	if err != nil {
		return
	}
	now := time.Now()
	tasks, err := store.ListStaleRunning(ctx,
		now.Add(-staleNodeHeartbeat),
		now.Add(-staleTaskIdle),
		now.Add(-staleTaskHard),
	)
	if err != nil {
		log.Printf("[StaleReaper] 查询僵尸任务失败: %v", err)
		return
	}
	reapList := func(list []*models.Task, msg string, node bool) {
		for _, task := range list {
			id := task.ID.Hex()
			if err := svc.UpdateTask(id, map[string]interface{}{
				"status":       models.TaskStatusFailed,
				"last_error":   msg,
				"completed_at": now,
			}); err != nil {
				log.Printf("[StaleReaper] 标记任务 %s 失败: %v", id, err)
				continue
			}
			if q := DefaultScanQueue(); q != nil {
				if _, err := q.CancelAll(ctx, id); err != nil {
					log.Printf("[StaleReaper] 取消任务 %s 的 River job 失败: %v", id, err)
				}
			}
			NotifyTaskCancel(id)
			if node {
				log.Printf("[StaleReaper] 已回收任务 %s（node=%s, updated=%s）", id, task.NodeID, task.UpdatedAt.Format(time.RFC3339))
			} else {
				log.Printf("[StaleReaper] 已回收无节点任务 %s（node=%s）", id, task.NodeID)
			}
		}
	}

	reapList(tasks, "执行节点离线或任务长时间无进展，已自动回收", true)

	if pending, err := store.ListStalePending(ctx, now.Add(-30*time.Minute)); err != nil {
		log.Printf("[StaleReaper] 查询无节点 pending 任务失败: %v", err)
	} else {
		reapList(pending, "指定的执行节点不存在，任务已自动回收", false)
	}

	requeuePendingWithoutJob(ctx)
}

// requeuePendingWithoutJob 自愈「任务行已建、river job 从未入队」的 pending 任务。
// 建任务（写 tasks 行）与入队（river insert）是两笔独立写，进程在中间崩溃会留下
// 永远 pending 的任务——孤儿回收只处理「job 存在但卡死」的另一半。2 分钟缓冲
// 避开创建中的任务；入队按 task_id 去重，重复补排被 river 吸收。
func requeuePendingWithoutJob(ctx context.Context) {
	r := repo.Default()
	if r == nil || r.Pool() == nil {
		return
	}
	rows, err := r.Pool().Query(ctx, `
		select t.id from tasks t
		 where t.status = 'pending'
		   and not t.is_scheduled
		   and t.created_at < now() - interval '2 minutes'
		   and not exists (
		       select 1 from river_job j
		        where j.kind = 'scan_task' and j.args->>'task_id' = t.id)`)
	if err != nil {
		// river_job 不存在（队列从未初始化的测试/旁路环境）：整段跳过。
		var pgErr *pgconn.PgError
		if errors.As(err, &pgErr) && pgErr.Code == "42P01" {
			return
		}
		log.Printf("[StaleReaper] 查询未入队 pending 任务失败: %v", err)
		return
	}
	ids := make([]string, 0, 8)
	for rows.Next() {
		var id string
		if err := rows.Scan(&id); err == nil {
			ids = append(ids, id)
		}
	}
	rows.Close()
	if err := rows.Err(); err != nil || len(ids) == 0 {
		return
	}
	q := DefaultScanQueue()
	if q == nil {
		return
	}
	for _, id := range ids {
		if err := q.Enqueue(ctx, id, 0); err != nil {
			log.Printf("[StaleReaper] 补入队任务 %s 失败: %v", id, err)
			continue
		}
		log.Printf("[StaleReaper] 任务 %s 此前未入队（崩溃窗口），已补排", id)
	}
}
