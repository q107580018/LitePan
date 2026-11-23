package store

import (
	"context"
	"encoding/json"
	"litepan/internal/domain"
)

type assistantRepo struct{ db *DB }

func (r *assistantRepo) Claim(ctx context.Context, id string, receipt domain.AssistantReceipt) (bool, error) {
	b, err := json.Marshal(receipt)
	if err != nil {
		return false, err
	}
	res, err := r.db.write.ExecContext(ctx, `UPDATE offline_download_tasks SET ai_receipt=? WHERE task_id=? AND ai_plan<>'' AND status='success' AND ai_receipt=''`, string(b), id)
	if err != nil {
		return false, wrapDB(err)
	}
	n, err := res.RowsAffected()
	return n == 1, wrapDB(err)
}
func (r *assistantRepo) Save(ctx context.Context, id string, receipt domain.AssistantReceipt) error {
	b, err := json.Marshal(receipt)
	if err != nil {
		return err
	}
	res, err := r.db.write.ExecContext(ctx, `UPDATE offline_download_tasks SET ai_receipt=? WHERE task_id=? AND ai_receipt<>''`, string(b), id)
	if err != nil {
		return wrapDB(err)
	}
	n, err := res.RowsAffected()
	if err == nil && n == 0 {
		return domain.Errf(domain.CodeNotFound)
	}
	return wrapDB(err)
}
func (r *assistantRepo) Recent(ctx context.Context) ([]domain.AssistantHistoryItem, error) {
	rows, err := r.db.read.QueryContext(ctx, `SELECT task_id,name,target_display_path,status,message,ai_receipt FROM offline_download_tasks WHERE ai_plan<>'' ORDER BY created_at DESC LIMIT 20`)
	if err != nil {
		return nil, wrapDB(err)
	}
	defer rows.Close()
	out := []domain.AssistantHistoryItem{}
	for rows.Next() {
		var item domain.AssistantHistoryItem
		var raw string
		if err := rows.Scan(&item.TaskID, &item.Name, &item.Path, &item.Status, &item.Message, &raw); err != nil {
			return nil, wrapDB(err)
		}
		if raw != "" {
			item.Receipt = json.RawMessage(raw)
		}
		out = append(out, item)
	}
	return out, wrapDB(rows.Err())
}
