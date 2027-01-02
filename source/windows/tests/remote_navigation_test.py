"""Exercise Nexora controlTab against real local Chromium pages.

Only the chrome.tabs and chrome.windows API boundary uses Playwright.
No native host, external navigation, login or account data is involved.
"""
import asyncio
import os
from pathlib import Path
from playwright.async_api import async_playwright

SCRIPTS = Path(__file__).resolve().parents[1] / "browser-extension"


async def run():
    async with async_playwright() as pw:
        browser = await pw.chromium.launch(
            executable_path=os.environ.get("NEXORA_TEST_CHROMIUM"),
            args=["--no-sandbox", "--disable-dev-shm-usage"])
        context = await browser.new_context()
        loads = []

        async def fixture(route):
            url = route.request.url
            if not url.startswith("https://local.test/"):
                return await route.abort()
            loads.append(url)
            name = url.split("/")[-1].split("?")[0]
            await route.fulfill(content_type="text/html", body=f"<title>{name}</title><h1>{name}</h1>")

        await context.route("**/*", fixture)
        controller = await context.new_page()
        live = {}
        selected = None

        async def api(method, tab_id, options):
            nonlocal selected
            if method == "create":
                tab_id = len(live) + 1
                live[tab_id] = await context.new_page()
                selected = tab_id
            page = live[tab_id]
            if method == "remove":
                await page.close()
                del live[tab_id]
                return
            if method in ("update", "create"):
                if options.get("active"):
                    selected = tab_id
                    await page.bring_to_front()
                if options.get("url"):
                    await page.goto(options["url"])
            elif method == "goBack":
                await page.go_back()
            elif method == "goForward":
                await page.go_forward()
            elif method == "reload":
                await page.reload()
            elif method == "focus":
                await page.bring_to_front()
            elif method != "get":
                raise ValueError(method)
            return dict(id=tab_id, windowId=tab_id, title=await page.title(),
                        url=page.url, active=tab_id == selected)

        await controller.expose_function("testAPI", api)
        for js in ("handoff.js", "remote.js"):
            await controller.add_script_tag(path=str(SCRIPTS / js))
        await controller.evaluate("""() => {
          globalThis.chrome ??= {};
          chrome.tabs = {create: opts => testAPI('create',0,opts)};
          for (const k of ['get','update','goBack','goForward','reload','remove'])
            chrome.tabs[k] = (id, opts={}) => testAPI(k,id,opts);
          chrome.windows = {update: (id, opts) => testAPI('focus',id,opts)};
        }""")

        async def command(op, tab=1, path="", host="local.test", ok=True):
            result = await controller.evaluate(
                "q => controlTab(q).then(() => true, () => false)",
                dict(op=op, tab=tab, host=host, url="https://local.test/" + path))
            assert result == ok, op

        await command("newtab", path="First?token=test-only")
        await command("newtab", path="Second")
        assert len(live) == 2 and selected == 2
        await command("activate")
        assert selected == 1
        row = await controller.evaluate("async () => remoteTab(await chrome.tabs.get(1))")
        assert row["Title"] == "First" and row["Host"] == "local.test" and "token" not in str(row)
        await command("navigate", path="Third")
        assert await live[1].title() == "Third"
        await command("back")
        assert await live[1].title() == "First"
        await command("forward")
        assert await live[1].title() == "Third"
        before = loads.count("https://local.test/Third")
        await command("reload")
        assert loads.count("https://local.test/Third") == before + 1
        await command("tabclose", host="changed.test", ok=False)
        assert len(live) == 2
        await command("tabclose")
        assert len(live) == 1 and 2 in live
        await command("reload", ok=False)
        await browser.close()
        print("PASS Chromium pages: create, select, title, URL filtering, navigate, back, forward, reload, stale host and tab, close")


if __name__ == "__main__":
    asyncio.run(run())
