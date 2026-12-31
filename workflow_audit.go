package utgard

import "time"

// validWorkflow compares independently projected rows, including timestamps
// not present as foreign keys in the scenario specifications.
func (e *Engine) validWorkflow(s state, entity string, v map[string]any) bool {
	row := func(pack, resource string) map[string]string {
		target := s
		target.N, target.R = pack, resource
		target.Page = e.entityIndex(entity, e.catalog[pack].Spec.Resources[resource].Entity, s.Page)

		return e.fields(target)
	}

	switch entity {
	case "build":
		project := row("projects", "projects")
		stage := row("pipelines", "stages")
		artifact := row("pipelines", "artifacts")
		status := stage["status"]
		finished := status + "_at"

		return project["status"] == "active" && project["id"] == v["project_id"] && v["id"] == stage["build_id"] &&
			v["id"] == artifact["build_id"] && stage["trigger"] == v["trigger"] && artifact["trigger"] == v["trigger"] &&
			status == v["status"] && orderedTimes(project["created_at"], v["committed_at"], v["created_at"],
			stage["created_at"], stage[finished], v[finished], artifact["created_at"])
	case "deployments_revisions":
		rollout := row("deployments", "rollouts")
		if rollout["environment"] != v["environment"] || rollout["build_id"] != v["build_id"] {
			return false
		}

		if rollout["status"] != "deployed" {
			return v["status"] == "staged" && v["released_at"] == nil
		}

		return v["status"] == "released" && orderedTimes(rollout["deployed_at"], v["created_at"], v["released_at"])
	case "esignature_envelopes":
		signer := row("esignature", "signers")
		signature := row("esignature", "signatures")

		return v["workflow"] == signer["workflow"] && signer["workflow"] == signature["workflow"] &&
			v["document_id"] == signer["document_id"] && signer["document_id"] == signature["document_id"] &&
			orderedTimes(v["created_at"], signer["created_at"], signature["created_at"], signer["signed_at"], signature["signed_at"], v["signed_at"])
	case "support_tickets":
		replies := row("support", "replies")
		if replies["status"] != "sent" {
			return true
		}

		if v["status"] == "resolved" || v["status"] == "closed" {
			status, _ := v["status"].(string)
			return orderedTimes(v["created_at"], replies["sent_at"], v[status+"_at"])
		}

		return orderedTimes(v["created_at"], replies["sent_at"])
	}

	return true
}

func orderedTimes(stamps ...any) bool {
	var previous time.Time

	for _, stamp := range stamps {
		raw, _ := stamp.(string)

		t, err := time.Parse(time.RFC3339, raw)
		if err != nil || t.Before(previous) {
			return false
		}

		previous = t
	}

	return true
}
