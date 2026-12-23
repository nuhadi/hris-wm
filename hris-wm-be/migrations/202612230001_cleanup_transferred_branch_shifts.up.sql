DELETE FROM attendance_shifts s
USING employee_directory d, employee_branch_transfers t
WHERE d.id = t.employee_id
  AND d.linked_user_id IS NOT NULL
  AND s.employee_id = d.linked_user_id
  AND s.branch_id = t.from_branch_id
  AND t.status IN ('Scheduled', 'Applied')
  AND s.work_date >= t.effective_date
  AND NOT EXISTS (
    SELECT 1 FROM attendance_events ev
    WHERE ev.employee_id = s.employee_id AND ev.work_date = s.work_date
  );

DELETE FROM attendance_published_shifts s
USING employee_directory d, employee_branch_transfers t
WHERE d.id = t.employee_id
  AND d.linked_user_id IS NOT NULL
  AND s.employee_id = d.linked_user_id
  AND s.branch_id = t.from_branch_id
  AND t.status IN ('Scheduled', 'Applied')
  AND s.work_date >= t.effective_date
  AND NOT EXISTS (
    SELECT 1 FROM attendance_events ev
    WHERE ev.employee_id = s.employee_id AND ev.work_date = s.work_date
  );
