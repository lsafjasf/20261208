package model

func (w *Workspace) Control(id string) *Control {
	for _, control := range w.Controls {
		if control.ID == id {
			return control
		}
	}
	return nil
}

func (w *Workspace) Attachment(id string) *Attachment {
	for i := range w.Attachments {
		if w.Attachments[i].ID == id {
			return &w.Attachments[i]
		}
	}
	return nil
}

func (w *Workspace) Permission(doc *PermissionDocument, controlID, version string) *PermissionBasis {
	for i := range doc.Controls {
		basis := &doc.Controls[i]
		if basis.ControlID == controlID && basis.Version == version {
			return basis
		}
	}
	return nil
}

func Contains(values []string, wanted string) bool {
	for _, value := range values {
		if value == wanted {
			return true
		}
	}
	return false
}
