package app

import (
	"context"
	"licentivo-launch/internal/adapters/licentivo"
	"licentivo-launch/internal/ports"
	"licentivo-launch/internal/storage"
)

func bridgePending() error {
	return problem(503, "LICENTIVO_BRIDGE_UNAVAILABLE", "Licentivo 账号授权连接暂不可用，请稍后重试或联系商家")
}
func (s *Service) bridgeWithKey(key string) (ports.LaunchBridge, error) {
	if s.config.BridgeFactory != nil {
		return s.config.BridgeFactory(key)
	}
	return licentivo.NewBridgeClient(LicentivoServiceURL, key, false)
}
func (s *Service) launchBridge(ctx context.Context) (ports.LaunchBridge, error) {
	var c storage.LicentivoConnection
	if s.db.WithContext(ctx).First(&c, "contract_version = ?", ports.LaunchBridgeVersion).Error != nil {
		return nil, bridgePending()
	}
	return s.bridgeForConnection(ctx, c.ID)
}

type secretCacheKey struct {
	id       string
	secretID string
}

func (s *Service) bridgeForConnection(ctx context.Context, id string) (ports.LaunchBridge, error) {
	var c storage.LicentivoConnection
	if s.db.WithContext(ctx).Select("id,credential_secret_id").First(&c, "id = ? AND contract_version = ?", id, ports.LaunchBridgeVersion).Error != nil {
		return nil, bridgePending()
	}
	cacheKey := secretCacheKey{id: c.ID, secretID: c.CredentialSecretID}
	if s.config.BridgeFactory == nil {
		if cached, ok := s.bridges.Load(cacheKey); ok {
			return cached.(ports.LaunchBridge), nil
		}
	}
	key, e := s.readSecret(ctx, c.CredentialSecretID)
	if e != nil {
		return nil, e
	}
	bridge, err := s.bridgeWithKey(string(key))
	if err == nil && s.config.BridgeFactory == nil {
		actual, _ := s.bridges.LoadOrStore(cacheKey, bridge)
		return actual.(ports.LaunchBridge), nil
	}
	return bridge, err
}

func purchaseReference(e storage.Entitlement) string {
	if e.LaunchPurchaseRef != nil {
		return *e.LaunchPurchaseRef
	}
	return e.ID
}
