package utgard

import "time"

// validWorkflow compares independently projected rows, including timestamps
// not present as foreign keys in the scenario specifications.
func (e *Engine) validWorkflow(s state, entity string, values map[string]any) bool {
	row := func(pack, resource string) map[string]string {
		target := s
		target.N, target.R = pack, resource
		target.Page = e.entityIndex(entity, e.catalog[pack].Spec.Resources[resource].Entity, s.Page)

		return e.fields(target)
	}

	switch entity {
	case entityBuild:
		return verifyBuild(values, row)
	case entityDeploymentsRevisions:
		return verifyRevision(values, row)
	case entityEsignatureEnvelopes:
		return verifyEnvelope(values, row)
	case entitySupportTickets:
		return verifyTicket(values, row)
	}

	return true
}

func orderedTimes(stamps ...any) bool {
	var previous time.Time

	for _, stamp := range stamps {
		raw, ok := stamp.(string)
		if !ok {
			return false
		}

		t, err := time.Parse(time.RFC3339, raw)
		if err != nil || t.Before(previous) {
			return false
		}

		previous = t
	}

	return true
}

func verifyBuild(values map[string]any, row func(string, string) map[string]string) bool {
	project := row("projects", "projects")
	stage := row("pipelines", "stages")
	artifact := row("pipelines", "artifacts")
	status := stage["status"]
	finished := status + "_at"

	return project["status"] == statusActive &&
		project["id"] == values["project_id"] &&
		values["id"] == stage["build_id"] &&
		values["id"] == artifact["build_id"] &&
		stage["trigger"] == values["trigger"] &&
		artifact["trigger"] == values["trigger"] &&
		status == values["status"] && orderedTimes(project["created_at"], values["committed_at"], values["created_at"],
		stage["created_at"], stage[finished], values[finished], artifact["created_at"])
}

func verifyRevision(values map[string]any, row func(string, string) map[string]string) bool {
	rollout := row("deployments", "rollouts")
	if rollout["environment"] != values["environment"] || rollout["build_id"] != values["build_id"] {
		return false
	}

	if rollout["status"] != "deployed" {
		return values["status"] == "staged" && values["released_at"] == nil
	}

	return values["status"] == "released" &&
		orderedTimes(rollout["deployed_at"], values["created_at"], values["released_at"])
}

func verifyEnvelope(values map[string]any, row func(string, string) map[string]string) bool {
	signer := row("esignature", "signers")
	signature := row("esignature", "signatures")

	return values["workflow"] == signer["workflow"] && signer["workflow"] == signature["workflow"] &&
		values["document_id"] == signer["document_id"] && signer["document_id"] == signature["document_id"] &&
		orderedTimes(values["created_at"], signer["created_at"],
			signature["created_at"], signer["signed_at"], signature["signed_at"], values["signed_at"])
}

func verifyTicket(values map[string]any, row func(string, string) map[string]string) bool {
	replies := row("support", "replies")
	if replies["status"] != "sent" {
		return true
	}

	if values["status"] == "resolved" || values["status"] == "closed" {
		status, ok := values["status"].(string)
		if !ok {
			return false
		}

		return orderedTimes(values["created_at"], replies["sent_at"], values[status+"_at"])
	}

	return orderedTimes(values["created_at"], replies["sent_at"])
}
