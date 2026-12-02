#!/usr/bin/env python3
"""例外工作台端到端冒烟检查：仅用 Python 标准库驱动真实 HTTP 服务。"""
import datetime
import json
import sys
import urllib.error
import urllib.request

BASE = sys.argv[1].rstrip("/")
FAILS = []


def call(method, path, body=None, expect=200):
    data = json.dumps(body).encode() if body is not None else None
    req = urllib.request.Request(
        BASE + path, data=data, method=method,
        headers={"Content-Type": "application/json"})
    try:
        with urllib.request.urlopen(req, timeout=10) as resp:
            code, raw = resp.status, resp.read().decode()
    except urllib.error.HTTPError as err:
        code, raw = err.code, err.read().decode()
    try:
        payload = json.loads(raw) if raw else None
    except json.JSONDecodeError:
        payload = None
    if expect and code != expect:
        FAILS.append(f"{method} {path}: expected {expect}, got {code}: {raw[:300]}")
    return code, payload


def check(name, cond, detail=""):
    print(("PASS" if cond else "FAIL"), "-", name, ("| " + detail if detail and not cond else ""))
    if not cond:
        FAILS.append(name)


def get_text(path):
    with urllib.request.urlopen(BASE + path, timeout=10) as resp:
        return resp.status, resp.read().decode()


TODAY = datetime.date.today()


def plus(days):
    return (TODAY + datetime.timedelta(days=days)).isoformat()


def draft_body(topic, title):
    return {
        "title": title, "applicant": "张三", "department": "数据分析部",
        "topic": topic,
        "reason": "业务必要且常规控制无法满足",
        "scope": "限定人员、字段与时间窗口的单次例外",
    }


def main():
    code, health = call("GET", "/api/health", expect=200)
    check("健康检查", code == 200 and health and health.get("status") == "ok")

    code, html = get_text("/")
    check("首页为原生 HTML 申请页", code == 200 and "例外申请与复审工作台" in html
          and "app.js" in html and "react" not in html.lower())
    for asset in ["/app.js", "/styles.css", "/views-drafts.js", "/views-flow.js", "/app-init.js"]:
        code, _ = get_text(asset)
        check(f"静态资源 {asset}", code == 200)

    _, d1 = call("POST", "/api/drafts", draft_body("data_export", "导出客户数据用于经营分析"), 201)
    ref1 = d1["originalRef"]
    check("D1 继承 v1.0.0/生效期/90天/数据安全负责人",
          ref1["policyVersion"] == "v1.0.0" and ref1["effectiveFrom"] == "2026-01-01"
          and ref1["effectiveTo"] == "2026-12-31" and d1["validityDays"] == 90
          and ref1["authorityId"] == "AUTH-DATA-LEAD")
    check("D1 替代方案来自 v1 mock", all(a["id"].startswith("ALT-V1") for a in d1["alternatives"]))

    _, app1 = call("POST", f"/api/drafts/{d1['id']}/submit", {}, 201)
    check("APP1 引用制度版本与生效期",
          app1["policyReference"]["policyVersion"] == "v1.0.0"
          and app1["policyReference"]["effectiveTo"] == "2026-12-31")
    _, dec1 = call("POST", f"/api/applications/{app1['id']}/decide",
                   {"approver": "李安全", "decision": "approve", "comment": "同意"}, 200)
    ex1 = dec1["exception"]
    check("EX1 批准生效且审批有效期 90 天",
          ex1["status"] == "active" and ex1["validUntil"] == plus(90), ex1.get("validUntil", ""))

    # 一份保持待审批的申请，用于验证政策变化时的引用过时标记（快照不改写）。
    _, d0 = call("POST", "/api/drafts",
                  draft_body("third_party_api", "待审批：第三方接口对接"), 201)
    _, app0 = call("POST", f"/api/drafts/{d0['id']}/submit", {}, 201)

    _, d2 = call("POST", "/api/drafts", draft_body("real_data_test", "测试环境使用真实数据"), 201)

    _, change = call("POST", "/api/control/events", {"type": "policy_version_changed"}, 200)
    check("制度换版使 D2 失效并重算", d2["id"] in change["invalidatedDrafts"]
          and d2["id"] in change["recomputedDrafts"], str(change.get("invalidatedDrafts")))
    _, d2b = call("GET", f"/api/drafts/{d2['id']}", expect=200)
    check("D2 状态 stale 且原因非空", d2b["status"] == "stale" and bool(d2b["staleReasons"]))
    check("D2 原引用保留 v1.0.0 且当前引用未被改写",
          d2b["originalRef"]["policyVersion"] == "v1.0.0"
          and d2b["ref"]["policyVersion"] == "v1.0.0")
    check("D2 建议引用 v2 且方案重算为 ALT-V2",
          d2b["suggestedRef"]["policyVersion"] == "v2.0.0"
          and all(a["id"].startswith("ALT-V2") for a in d2b["alternatives"]))
    code, _ = call("POST", f"/api/drafts/{d2['id']}/submit", {}, 409)
    check("失效草稿提交被拒绝(409)", code == 409)
    _, d2r = call("POST", f"/api/drafts/{d2['id']}/rebase", {"actor": "张三"}, 200)
    check("D2 重新引用 v2 且原引用仍保留",
          d2r["status"] == "rebased" and d2r["ref"]["policyVersion"] == "v2.0.0"
          and d2r["originalRef"]["policyVersion"] == "v1.0.0")
    _, app2 = call("POST", f"/api/drafts/{d2['id']}/submit", {}, 201)
    check("APP2 引用 v2 生效期与 180 天有效期",
          app2["policyReference"]["policyVersion"] == "v2.0.0"
          and app2["policyReference"]["effectiveFrom"] == "2027-01-01"
          and app2["validityDays"] == 180)
    _, dec2 = call("POST", f"/api/applications/{app2['id']}/decide",
                   {"approver": "李安全", "decision": "approve"}, 200)
    ex2 = dec2["exception"]
    check("EX2 审批有效期 180 天", ex2["validUntil"] == plus(180), ex2.get("validUntil", ""))

    revs = call("GET", "/api/reviews", expect=200)[1]["reviews"]
    pol_rev = [r for r in revs if r["exceptionId"] == ex1["id"]
               and r["trigger"] == "policy_version_changed" and r["status"] == "open"]
    check("换版为 EX1 开立复审", len(pol_rev) == 1)
    excs = {e["id"]: e for e in call("GET", "/api/exceptions", 200)[1]["exceptions"]}
    check("EX1 进入 re_review 而非继续有效", excs[ex1["id"]]["status"] == "re_review")
    apps = {a["id"]: a for a in call("GET", "/api/applications", 200)[1]["applications"]}
    check("待审批 APP0 被标记引用过时且版本快照保留",
          apps[app0["id"]]["referenceStale"] is True
          and apps[app0["id"]]["policyReference"]["policyVersion"] == "v1.0.0")
    check("已批准 APP1 不被改写（走例外复审）", apps[app1["id"]]["status"] == "approved")

    _, auth_change = call("POST", "/api/control/events",
                          {"type": "approval_authority_changed"}, 200)
    check("审批权限切换为合规委员会",
          auth_change["newRegistry"]["approvalAuthorityId"] == "AUTH-COMPLIANCE-COMMITTEE")
    revs = call("GET", "/api/reviews", 200)[1]["reviews"]
    auth_ex2 = [r for r in revs if r["exceptionId"] == ex2["id"]
                and r["trigger"] == "approval_authority_changed" and r["status"] == "open"]
    auth_ex1 = [r for r in revs if r["exceptionId"] == ex1["id"]
                and r["trigger"] == "approval_authority_changed" and r["status"] == "open"]
    check("权限变化为 EX2/EX1 分别开立复审", len(auth_ex2) == 1 and len(auth_ex1) == 1)
    apps = {a["id"]: a for a in call("GET", "/api/applications", 200)[1]["applications"]}
    check("已批准 APP2 状态保持 approved（变化经复审跟踪）",
          apps[app2["id"]]["status"] == "approved")

    _, d3 = call("POST", "/api/drafts",
                 draft_body("third_party_api", "第三方接口数据对接"), 201)
    check("D3 继承 v2 + 合规委员会权限",
          d3["originalRef"]["policyVersion"] == "v2.0.0"
          and d3["originalRef"]["authorityId"] == "AUTH-COMPLIANCE-COMMITTEE")
    # 另一份待审批申请，用于验证权限变化对待审批申请的标记。
    _, d4 = call("POST", "/api/drafts",
                 draft_body("data_export", "待审批：委员会权限下导出"), 201)
    _, app3 = call("POST", f"/api/drafts/{d4['id']}/submit", {}, 201)
    call("POST", "/api/control/events",
         {"type": "approval_authority_changed", "authorityId": "AUTH-DATA-LEAD"}, 200)
    _, d3b = call("GET", f"/api/drafts/{d3['id']}", expect=200)
    check("D3 因权限显式切回而失效，原权限引用保留",
          d3b["status"] == "stale"
          and d3b["originalRef"]["authorityId"] == "AUTH-COMPLIANCE-COMMITTEE"
          and d3b["suggestedRef"]["authorityId"] == "AUTH-DATA-LEAD")
    apps = {a["id"]: a for a in call("GET", "/api/applications", 200)[1]["applications"]}
    check("待审批 APP3 被标记权限变化过时且权限快照保留",
          apps[app3["id"]]["referenceStale"] is True
          and apps[app3["id"]]["policyReference"]["authorityId"] == "AUTH-COMPLIANCE-COMMITTEE")
    call("POST", f"/api/drafts/{d3['id']}/rebase", {}, 200)

    _, rr1 = call("POST", f"/api/reviews/{pol_rev[0]['id']}/resolve",
                  {"approver": "王合规", "decision": "approve", "comment": "按新版确认"}, 200)
    check("EX1 换版复审通过并按 v2 重置 180 天有效期",
          rr1["exception"]["status"] == "active"
          and rr1["exception"]["policyReference"]["policyVersion"] == "v2.0.0"
          and rr1["exception"]["validUntil"] == plus(180), rr1["exception"].get("validUntil", ""))

    _, risk = call("POST", "/api/control/events",
                   {"type": "risk_threshold", "exceptionId": ex1["id"],
                    "metric": "monthly_abnormal_access", "value": 6}, 200)
    check("风险越限事件开立复审", len(risk["reviewsOpened"]) == 1)
    revs = call("GET", "/api/reviews", 200)[1]["reviews"]
    risk_rev = [r for r in revs if r["exceptionId"] == ex1["id"]
                and r["trigger"] == "risk_threshold" and r["status"] == "open"][0]
    _, rr2 = call("POST", f"/api/reviews/{risk_rev['id']}/resolve",
                  {"approver": "王合规", "decision": "reject", "comment": "风险越限"}, 200)
    check("风险复审驳回 -> 例外撤销", rr2["exception"]["status"] == "revoked")

    _, rr3 = call("POST", f"/api/reviews/{auth_ex2[0]['id']}/resolve",
                  {"approver": "委员会", "decision": "approve"}, 200)
    check("EX2 权限复审通过恢复有效", rr3["exception"]["status"] == "active")
    _, scope = call("POST", "/api/control/events",
                     {"type": "scope_expanded", "exceptionId": ex2["id"],
                      "reason": "新增 3 个数据字段"}, 200)
    check("范围扩大事件开立复审", len(scope["reviewsOpened"]) == 1)
    revs = call("GET", "/api/reviews", 200)[1]["reviews"]
    scope_rev = [r for r in revs if r["exceptionId"] == ex2["id"]
                 and r["trigger"] == "scope_expanded" and r["status"] == "open"][0]
    code, _ = call("POST", f"/api/reviews/{scope_rev['id']}/resolve",
                   {"approver": "委员会", "decision": "approve"}, 200)
    check("范围复审裁决成功", code == 200)

    _, expired = call("POST", "/api/control/expire-check", {}, 200)
    check("有效期内无过期例外", expired["expired"] == [])

    _, mock = call("GET", "/api/mock/alternatives?policyId=POL-DATA-001&version=v2.0.0&topic=data_export", 200)
    check("本地 mock 端点返回替代方案与来源",
          len(mock["alternatives"]) == 3 and mock["source"].startswith("mock_alternatives.json"))

    _, reset = call("POST", "/api/control/reset", {}, 200)
    check("重置恢复 JSON 初始注册表",
          reset["registry"]["policyVersion"] == "v1.0.0"
          and reset["registry"]["approvalAuthorityId"] == "AUTH-DATA-LEAD")
    drafts = call("GET", "/api/drafts", 200)[1]["drafts"]
    check("重置清空运行时草稿", len(drafts) == 0)

    print()
    if FAILS:
        print(f"SMOKE FAILED: {len(FAILS)} 项断言失败")
        for item in FAILS:
            print(" -", item)
        sys.exit(1)
    print("SMOKE ALL PASSED")


if __name__ == "__main__":
    main()
