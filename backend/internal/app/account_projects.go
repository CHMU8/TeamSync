package app

import "strings"

func (r *Request) attachAccountProjects(accounts Rows) {
	if len(accounts) == 0 {
		return
	}
	args := []any{r.actor()}
	placeholders := []string{}
	byUser := map[string]Object{}
	projects := map[string]map[string]Object{}
	for _, account := range accounts {
		uid := account.String("id")
		account["projects"] = Rows{}
		byUser[uid], projects[uid] = account, map[string]Object{}
		args = append(args, uid)
		placeholders = append(placeholders, "?")
	}
	for _, row := range r.query(`SELECT pm.user_id,p.id,p.name,p.status,pr.role_code FROM ts_project_member pm JOIN ts_project p ON p.id=pm.project_id JOIN ts_project_member viewer ON viewer.project_id=p.id AND viewer.user_id=? LEFT JOIN ts_project_role pr ON pr.project_id=p.id AND pr.user_id=pm.user_id WHERE pm.user_id IN (`+strings.Join(placeholders, ",")+`) ORDER BY p.name,p.id,pr.role_code`, args...) {
		uid, pid := row.String("user_id"), row.String("id")
		project := projects[uid][pid]
		if project == nil {
			project = Object{"id": pid, "name": row.String("name"), "status": row.String("status"), "roles": []string{}}
			projects[uid][pid] = project
			byUser[uid]["projects"] = append(byUser[uid]["projects"].(Rows), project)
		}
		if byUser[uid].Bool("platformAdmin") {
			project["roles"] = append([]string{}, projectRoles...)
		} else if role := row.String("role_code"); role != "" {
			project["roles"] = append(project["roles"].([]string), role)
		}
	}
}
