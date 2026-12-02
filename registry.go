package main

// ensureRegistryLocked 校验持久化状态中的当前指针仍能在 JSON 配置中解析；
// 配置变化或旧 state.json 缺字段时回退到 policies.json 的 current。
// 调用方需持有锁（NewStore 构造期无并发，亦可调用）。
func (s *Store) ensureRegistryLocked() {
	reg := &s.state.Registry
	if s.findPolicyVersionLocked(reg.PolicyID, reg.PolicyVersion) == nil {
		reg.PolicyID = s.cfg.Policies.Current.PolicyID
		reg.PolicyVersion = s.cfg.Policies.Current.PolicyVersion
	}
	if s.findAuthorityLocked(reg.ApprovalAuthorityID) == nil {
		reg.ApprovalAuthorityID = s.cfg.Policies.Current.ApprovalAuthorityID
	}
}
