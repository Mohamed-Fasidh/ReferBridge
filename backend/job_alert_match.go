package main

import (
	"context"
	"database/sql"
	"fmt"
)

// matchJobAlertPage shares search semantics and returns ascending IDs after a
// supplied cursor. It only finds matches; it does not schedule or deliver them.
func matchJobAlertPage(ctx context.Context, tx *sql.Tx, raw []byte, after int64, limit int) ([]int64, error) {
	if after < 0 || limit < 1 || limit > 100 {
		return nil, fmt.Errorf("invalid alert page")
	}
	query, err := savedSearchQuery(raw)
	if err != nil {
		return nil, err
	}
	filter, err := parseJobSearch(query)
	if err != nil {
		return nil, err
	}
	args := jobSearchArgs(filter)
	args = append(args, after, limit)
	rs, err := tx.QueryContext(ctx, "SELECT j.id"+jobSearchWhere+" AND j.id>$14 ORDER BY j.id ASC LIMIT $15", args...)
	if err != nil {
		return nil, err
	}
	result := []int64{}
	for rs.Next() {
		var id int64
		if err = rs.Scan(&id); err != nil {
			break
		}
		result = append(result, id)
	}
	if err == nil {
		err = rs.Err()
	}
	closeErr := rs.Close()
	if err == nil {
		err = closeErr
	}
	if err != nil {
		return nil, err
	}
	return result, nil
}

// Unrecorded matches are selected without a high-water ID. A job committed
// late can therefore still be found on a later scan. The caller must lock and
// recheck the saved search and record matches in the same transaction as the
// eventual notification; this helper does not deliver anything.
func matchUnrecordedJobAlerts(ctx context.Context, tx *sql.Tx, raw []byte, searchID, generation int64, limit int) ([]int64, error) {
	if searchID <= 0 || generation <= 0 || limit < 1 || limit > 100 {
		return nil, fmt.Errorf("invalid alert selection")
	}
	query, err := savedSearchQuery(raw)
	if err != nil {
		return nil, err
	}
	filter, err := parseJobSearch(query)
	if err != nil {
		return nil, err
	}
	args := jobSearchArgs(filter)
	args = append(args, searchID, generation, limit)
	rs, err := tx.QueryContext(ctx, "SELECT j.id"+jobSearchWhere+" AND NOT EXISTS (SELECT 1 FROM job_alert_matches a WHERE a.search_id=$14 AND a.generation=$15 AND a.job_id=j.id) ORDER BY j.id ASC LIMIT $16", args...)
	if err != nil {
		return nil, err
	}
	result := []int64{}
	for rs.Next() {
		var id int64
		if err = rs.Scan(&id); err != nil {
			break
		}
		result = append(result, id)
	}
	if err == nil {
		err = rs.Err()
	}
	closeErr := rs.Close()
	if err == nil {
		err = closeErr
	}
	if err != nil {
		return nil, err
	}
	return result, nil
}
