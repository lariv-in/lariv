# `lariv.hr_script_env`

`lariv.hr_script_env` exposes core HR entities (`hr_employees`, `hr_ex_employees`, `hr_applicants`, `hr_job_forms`, `hr_preferences`, `hr_leave_calc_preferences`) as contextual Lua `script_env` bindings and HITL-gated tools.

Sibling HR plugins now have dedicated adapters: `lariv.hr_attendance_script_env`, `lariv.hr_holidays_script_env`, `lariv.hr_id_cards_script_env`, `lariv.hr_leaves_script_env`, and `lariv.hr_overtime_script_env`.

## Surface Area

- **Regular Lua bindings (15)**:
  - Employees: `get_employee`, `employee_for_user`, `search_employees`, `managed_applicant_ids`, `user_is_leave_manager`
  - Ex-employees: `get_ex_employee`, `search_ex_employees`
  - Applicants: `get_applicant`, `search_applicants`
  - Job forms: `get_job_form`, `search_job_forms`, `create_job_form`, `update_job_form`
  - Preferences: `get_hr_preferences`, `get_leave_calc_preferences`
- **HITL tools (13)**:
  - Employees: `create_employee` (requires existing `user_id`), `update_employee`, `delete_employee`, `terminate_employee`
  - Ex-employees: `create_ex_employee`, `update_ex_employee`, `delete_ex_employee`
  - Applicants: `create_applicant`, `update_applicant`, `delete_applicant`
  - Job forms: `delete_job_form`
  - Preferences: `update_hr_preferences`, `update_leave_calc_preferences`

Employee read bindings include `present_address_id`, `permanent_address_id`, and joined address fields (`present_address`, `present_address_line_2`, `present_address_landmark`, `present_address_city`, `present_pin_code`, `present_district`, `present_state_name`, and the matching `permanent_*` keys). `create_employee` and `update_employee` accept `present_address_id` and `permanent_address_id` to link records from `lariv.addresses_script_env` (and `clear_fields` accepts both ID columns to unlink them).
