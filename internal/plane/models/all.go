package models

// All lists every table. The tests hold the migrations against it.
func All() []any {
	return []any{
		&User{}, &Project{}, &ProjectMember{}, &SystemSettings{}, &RefreshToken{},
		&Service{}, &ServiceCredential{}, &Stack{},
		&ProjectSecret{}, &ProjectSecretVersion{},
		&GitIntegration{}, &GitIntegrationShare{},
		&AppLog{}, &AuditLog{}, &Notification{},
		&Webhook{}, &WebhookDelivery{},
		&WorkerNode{}, &CertificateAuthority{}, &IssuedCertificate{}, &WorkerRegistrationToken{},
		&BackupConfig{}, &BackupRecord{}, &DatabasePort{},
		&VolumeOwner{}, &DomainOwner{}, &LoadedImage{},
	}
}
