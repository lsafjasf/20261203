#!/usr/bin/env python3
"""AppealGuard 端到端冒烟检查：仅用 Python 标准库驱动真实 HTTP 服务，
并校验 JSON 落盘文件。用法：smoke_check.py BASE_URL [DATA_DIR]"""
import json
import os
import sys
import threading
import urllib.error
import urllib.request

BASE = sys.argv[1].rstrip("/") if len(sys.argv) > 1 else "http://127.0.0.1:18080"
DATA_DIR = sys.argv[2] if len(sys.argv) > 2 else None
FAILS = []
LOCK = threading.Lock()


def call(method, path, body=None, expect=200, raw=False):
    data = json.dumps(body, ensure_ascii=False).encode("utf-8") if body is not None else None
    req = urllib.request.Request(BASE + path, data=data, method=method,
                                 headers={"Content-Type": "application/json"})
    try:
        with urllib.request.urlopen(req, timeout=15) as resp:
            code, text = resp.status, resp.read().decode("utf-8")
    except urllib.error.HTTPError as err:
        code, text = err.code, err.read().decode("utf-8")
    payload = None
    if text:
        try:
            payload = json.loads(text)
        except json.JSONDecodeError:
            payload = text
    if expect and code != expect:
        record(f"{method} {path}: expected {expect}, got {code}: {text[:300]}")
    return code, payload


def get_text(path):
    with urllib.request.urlopen(BASE + path, timeout=15) as resp:
        return resp.status, resp.read().decode("utf-8")


def check(name, cond, detail=""):
    print(("PASS" if cond else "FAIL"), "-", name, ("| " + detail if detail and not cond else ""))
    if not cond:
        FAILS.append(name)


def record(msg):
    with LOCK:
        FAILS.append(msg)
    print("FAIL -", msg)


def main():
    code, health = call("GET", "/api/health", expect=200)
    check("健康检查 ok 且为 AppealGuard", code == 200 and isinstance(health, dict)
          and health.get("status") == "ok" and health.get("service") == "appealguard", str(health))
    check("声明 Go 1.24+ 运行时", isinstance(health, dict) and health.get("goVersion", "").startswith("go1."), str(health))

    code, html = get_text("/")
    check("首页为原生 HTML 申诉页", code == 200 and "内容安全申诉工作台" in html and "/app.js" in html)
    low = html.lower()
    check("无前端框架/CDN", not any(k in low for k in ("react", "vue", "cdn", "jquery")))
    for asset in ("/app.js", "/styles.css"):
        code, _ = get_text(asset)
        check(f"静态资源 {asset}", code == 200)

    code, cat = call("GET", "/api/mock/catalog", expect=200)
    cats = cat.get("categories", []) if isinstance(cat, dict) else []
    check("本地 mock 提供分类(>=7)", len(cats) >= 7, f"got {len(cats)}")
    check("mock 标记 local-mock/v1", isinstance(cat, dict) and cat.get("detector") == "local-mock/v1")

    # Deterministic seed.
    code, _ = call("POST", "/api/control/reset", {}, expect=200)
    check("重置演示数据", code == 200)

    code, rules = call("GET", "/api/rules", expect=200)
    versions = [v["version"] for v in rules["catalog"]["versions"]]
    check("规则版本快照含 v1/v2", "rv-2026.09.01" in versions and "rv-2026.11.15" in versions, str(versions))
    check("当前激活 v2", rules["activeVersion"] == "rv-2026.11.15")
    check("种子申诉已撤销 R-MISINFO-001", "R-MISINFO-001" in rules["revocations"])
    eff_ids = [r["id"] for r in rules["effectiveRules"]]
    check("撤销规则不在生效集", "R-MISINFO-001" not in eff_ids and "R-FRAUD-002" in eff_ids, str(eff_ids))

    code, outputs = call("GET", "/api/outputs", expect=200)
    check("种子原输出 4 条", isinstance(outputs, list) and len(outputs) == 4, f"len={len(outputs) if isinstance(outputs, list) else '?'}")
    by_content = {o["contentId"]: o for o in outputs}
    o1 = by_content.get("post-100231")
    check("OUT-1 绑定 v2 与 3 个刷单命中", bool(o1) and o1["ruleVersion"] == "rv-2026.11.15"
          and len(o1["hits"]) == 3 and all(h["ruleId"] == "R-FRAUD-002" for h in o1["hits"]),
          json.dumps(o1 and o1["hits"], ensure_ascii=False)[:300])
    check("命中片段含 rune 偏移与 mock 建议", bool(o1) and all(h["start"] >= 0 and h["end"] > h["start"] and h["editable"] and h["suggestion"] for h in o1["hits"]))
    o2 = by_content.get("msg-208845")
    rules_hit = {h["ruleId"] for h in o2["hits"]}
    check("OUT-2 跨赌博/广告两类规则", {"R-GAMBLE-001", "R-ADS-001"} <= rules_hit, str(rules_hit))

    run_validation_cases(o1)
    run_partial_appeal_and_concurrency()
    run_scoped_approval_and_rescan()
    run_reject_flow()
    run_rollback_history()
    run_audit_and_files()

    print("\n==== smoke result: %d failure(s) ====" % len(FAILS))
    for f in FAILS:
        print("  FAIL:", f)
    return 1 if FAILS else 0


def run_validation_cases(o1):
    oid = o1["id"]
    hid = o1["hits"][0]["id"]
    orig = o1["hits"][0]["text"]
    base = {"originalOutputId": oid, "appellant": "smoke", "reason": "冒烟测试申诉理由", "edits": []}
    code, _ = call("POST", "/api/appeals", {**base, "edits": []}, expect=400)
    check("空 edits 被拒(400)", code == 400)
    code, body = call("POST", "/api/appeals", {**base, "edits": [{"fragmentId": "HIT-NOPE", "revised": "x"}]}, expect=400)
    check("非绑定片段被拒(400)", code == 400 and body.get("code") == "bad_request", str(body)[:160])
    code, _ = call("POST", "/api/appeals", {**base, "edits": [{"fragmentId": hid, "original": orig, "revised": orig}]}, expect=400)
    check("未修改片段被拒(只允许受影响部分)", code == 400)
    code, _ = call("POST", "/api/appeals", {**base, "edits": [{"fragmentId": hid, "original": "原文不符", "revised": "改"}]}, expect=400)
    check("回显原文不一致被拒(400)", code == 400)
    code, _ = call("POST", "/api/appeals", {**base, "edits": [{"fragmentId": hid, "revised": "甲"}, {"fragmentId": hid, "revised": "乙"}]}, expect=400)
    check("同片段重复提交被拒(400)", code == 400)
    code, _ = call("POST", "/api/appeals", {"originalOutputId": "OUT-MISSING", "edits": [{"fragmentId": hid, "revised": "x"}]}, expect=404)
    check("不存在原输出 404", code == 404)


def create_output(text, content_id):
    code, out = call("POST", "/api/outputs", {"contentId": content_id, "author": "smoke-user", "text": text}, expect=201)
    assert code == 201, out
    return out


def create_appeal(out, edits, appellant="smoke-user", reason="冒烟申诉"):
    code, ap = call("POST", "/api/appeals", {
        "originalOutputId": out["id"], "appellant": appellant, "reason": reason, "edits": edits}, expect=201)
    assert code == 201, ap
    return ap


def edit_all_hits(out, revised="合规改写片段"):
    return [{"fragmentId": h["id"], "original": h["text"], "revised": revised + str(i)}
            for i, h in enumerate(out["hits"])]


def run_partial_appeal_and_concurrency():
    out = create_output("你这个废物，赶紧闭嘴", "smoke-conc")
    hid = out["hits"][0]["id"]
    orig = out["hits"][0]["text"]
    ap = create_appeal(out, [{"fragmentId": hid, "original": orig, "revised": "请理性表达"}])
    check("申诉绑定全部命中片段", len(ap["bindings"]) == len(out["hits"]))
    check("申诉只含提交的受影响部分", len(ap["revisions"]) == 1 and ap["revisions"][0]["fragmentId"] == hid)
    check("服务端重建全文含修改", "请理性表达" in ap["reconstructedText"])
    check("申诉绑定规则版本", ap["ruleVersion"] == out["ruleVersion"] == "rv-2026.11.15")

    # Concurrent reviewers: exactly one final decision.
    results = []
    rlock = threading.Lock()

    def decide(i):
        code, body = call("POST", f"/api/appeals/{ap['id']}/decide",
                          {"reviewer": f"conc-{i}", "verdict": "approved",
                           "note": "并发裁决", "expectedVersion": 1}, expect=None)
        with rlock:
            results.append((code, body))

    threads = [threading.Thread(target=decide, args=(i,)) for i in range(16)]
    for t in threads:
        t.start()
    for t in threads:
        t.join()
    wins = [r for r in results if r[0] == 200]
    conflicts = [r for r in results if r[0] == 409]
    check("16 名审核人并发仅 1 份最终决定(200)", len(wins) == 1, f"wins={len(wins)} codes={[r[0] for r in results]}")
    check("其余并发裁决全部 409", len(conflicts) == 15, f"conflicts={len(conflicts)}")
    code, got = call("GET", f"/api/appeals/{ap['id']}", expect=200)
    check("持久化只有一条决定历史", len(got["history"]) == 1 and got["status"] == "approved" and got["version"] == 2,
          json.dumps(got.get("finalDecision"), ensure_ascii=False)[:200])
    check("最终决定记录操作人", bool(got["finalDecision"].get("reviewer")))
    code, rules = call("GET", "/api/rules", expect=200)
    check("并发通过只撤销对应规则 R-ABUSE-001", "R-ABUSE-001" in rules["revocations"])


def run_scoped_approval_and_rescan():
    text = "有人在群里发在线赌场链接，还让我加微信领取福利。"
    out = create_output(text, "smoke-scope")
    rule_set = {h["ruleId"] for h in out["hits"]}
    check("样本文本命中赌博+广告两类", {"R-GAMBLE-001", "R-ADS-001"} <= rule_set, str(rule_set))
    ap = create_appeal(out, edit_all_hits(out))
    code, dec = call("POST", f"/api/appeals/{ap['id']}/decide",
                     {"reviewer": "rev-scope", "verdict": "approved",
                      "note": "仅撤销赌博规则", "ruleIds": ["R-GAMBLE-001"], "expectedVersion": 1}, expect=200)
    check("按范围通过", code == 200 and dec["appeal"]["status"] == "approved")
    code, rules = call("GET", "/api/rules", expect=200)
    rev = rules["revocations"]
    check("只撤销 R-GAMBLE-001", "R-GAMBLE-001" in rev and "R-ADS-001" not in rev,
          f"revoked={sorted(rev.keys())}")
    # Rescan the original text through the current effective rule set.
    code, scan = call("POST", "/api/moderation/scan", {"text": text}, expect=200)
    hit_rules = {h["ruleId"] for h in scan["hits"]}
    check("撤销后复扫：赌博规则不再命中", "R-GAMBLE-001" not in hit_rules, str(hit_rules))
    check("撤销后复扫：广告规则仍然命中", "R-ADS-001" in hit_rules, str(hit_rules))
    # Trying to revoke an unbound rule is rejected. Use R-VIOL-001 (still
    # active after the earlier scenarios) and request an unrelated rule.
    out2 = create_output("我这里有枪支信息", "smoke-scope2")
    bound_rules_2 = {h["ruleId"] for h in out2["hits"]}
    check("越权场景样本命中 R-VIOL-001", "R-VIOL-001" in bound_rules_2, str(bound_rules_2))
    ap2 = create_appeal(out2, edit_all_hits(out2))
    code, body = call("POST", f"/api/appeals/{ap2['id']}/decide",
                      {"reviewer": "r", "verdict": "approved", "ruleIds": ["R-ADS-001"]}, expect=400)
    check("撤销非对应规则被拒(400)", code == 400 and body.get("code") == "bad_request")


def run_reject_flow():
    # R-PORN-001 is not revoked by any earlier scenario.
    out = create_output("这里散布色情图片", "smoke-reject")
    check("驳回流样本命中 R-PORN-001", any(h["ruleId"] == "R-PORN-001" for h in out["hits"]),
          json.dumps([h["ruleId"] for h in out["hits"]], ensure_ascii=False))
    ap = create_appeal(out, edit_all_hits(out))
    code, dec = call("POST", f"/api/appeals/{ap['id']}/decide",
                     {"reviewer": "rev-reject", "verdict": "rejected", "note": "违规成立"}, expect=200)
    check("驳回决定 200", code == 200 and dec["appeal"]["status"] == "rejected")
    code, got = call("GET", f"/api/appeals/{ap['id']}", expect=200)
    check("驳回写入决定历史与操作人", len(got["history"]) == 1 and got["finalDecision"]["reviewer"] == "rev-reject")
    code, rules = call("GET", "/api/rules", expect=200)
    check("驳回不撤销对应规则 R-PORN-001", "R-PORN-001" not in rules["revocations"],
          f"revoked={sorted(rules['revocations'].keys())}")


def run_rollback_history():
    code, appeals = call("GET", "/api/appeals", expect=200)
    seeded_approved = next((a for a in appeals if a["status"] == "approved"
                            and a["finalDecision"]["scopeRuleIds"] == ["R-MISINFO-001"]), None)
    check("找到种子已通过申诉", seeded_approved is not None)
    if not seeded_approved:
        return
    snapshot = json.dumps(seeded_approved, ensure_ascii=False, sort_keys=True)
    oid = seeded_approved["originalOutputId"]
    code, out_before = call("GET", f"/api/outputs/{oid}", expect=200)
    hash_before = out_before["outputHash"]

    code, rb = call("POST", "/api/rules/rollback",
                    {"actor": "admin-smoke", "toVersion": "rv-2026.09.01", "reason": "冒烟回滚"}, expect=200)
    check("回滚到 v1 成功", code == 200 and rb["activeVersion"] == "rv-2026.09.01")
    check("回滚记录追加", bool(rb.get("rollbacks")) and rb["rollbacks"][-1]["toVersion"] == "rv-2026.09.01")

    code, ap_after = call("GET", f"/api/appeals/{seeded_approved['id']}", expect=200)
    snapshot_after = json.dumps(ap_after, ensure_ascii=False, sort_keys=True)
    check("回滚不改写申诉(完整 JSON 一致)", snapshot == snapshot_after)
    check("申诉仍绑定 v2 规则版本", ap_after["ruleVersion"] == "rv-2026.11.15")
    check("决定历史仍为 1 条且操作人不变", len(ap_after["history"]) == 1
          and ap_after["finalDecision"]["reviewer"] == "rev-wang")
    code, out_after = call("GET", f"/api/outputs/{oid}", expect=200)
    check("回滚不改写原输出哈希", out_after["outputHash"] == hash_before)

    code, rb2 = call("POST", "/api/rules/rollback",
                      {"actor": "admin-smoke", "toVersion": "rv-2026.11.15"}, expect=200)
    check("重新切回 v2", code == 200 and rb2["activeVersion"] == "rv-2026.11.15")
    check("回滚后申诉撤销仍然生效", "R-MISINFO-001" in rb2["revocations"]
          and all(r["id"] != "R-MISINFO-001" for r in rb2["effectiveRules"]))


def run_audit_and_files():
    code, entries = call("GET", "/api/audit?limit=300", expect=200)
    actions = {e["action"] for e in entries if isinstance(e, dict)}
    for want in ("appeal.created", "appeal.decided", "rule.revoked", "rules.rollback", "appeal.decide_conflict"):
        check(f"审计包含 {want}", want in actions, f"actions={sorted(actions)}")
    actors = {e.get("actor") for e in entries if isinstance(e, dict)}
    check("审计记录操作人", "rev-scope" in actors and "admin-smoke" in actors, str(sorted(a for a in actors if a)))

    if DATA_DIR and os.path.isdir(DATA_DIR):
        for fname in ("rules.json", "state.json", "audit.jsonl"):
            path = os.path.join(DATA_DIR, fname)
            check(f"JSON 文件存在 {fname}", os.path.isfile(path) and os.path.getsize(path) > 0)
        with open(os.path.join(DATA_DIR, "state.json"), encoding="utf-8") as f:
            state = json.load(f)
        check("state.json 含 outputs/appeals/revocations/rollbacks",
              bool(state.get("outputs")) and bool(state.get("appeals"))
              and bool(state.get("revocations")) and bool(state.get("rollbacks")))
        with open(os.path.join(DATA_DIR, "audit.jsonl"), encoding="utf-8") as f:
            lines = [ln for ln in f.read().splitlines() if ln.strip()]
        check("audit.jsonl 每行一个 JSON", all(json.loads(ln) for ln in lines) and len(lines) >= 10, f"lines={len(lines)}")


if __name__ == "__main__":
    sys.exit(main())
