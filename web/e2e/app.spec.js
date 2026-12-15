import { expect, test } from "@playwright/test";

const ADMIN_USER = "admin";
const ADMIN_PASS = "e2e-pass-123";

test.describe("WhatsApp Reminder E2E", () => {
  test("desktop auth, theme/lang, picker modal, reminder CRUD, QR state, and logout", async ({ page }) => {
    await page.setViewportSize({ width: 1280, height: 800 });

    await page.goto("/");
    await expect(page.locator("#login-view")).toBeVisible();
    await expect(page.locator("#logout-btn")).toBeHidden();
    await expect(page.locator("#app-version")).toBeVisible();
    await expect(page.locator("#app-version")).toHaveText("vdev");

    await page.fill("#login-username", ADMIN_USER);
    await page.fill("#login-password", "wrong-pass");
    await expect(page.locator("#eye-open")).toBeVisible();
    await expect(page.locator("#eye-closed")).toBeHidden();
    await page.click("#toggle-password");
    await expect(page.locator("#login-password")).toHaveAttribute("type", "text");
    await expect(page.locator("#eye-open")).toBeHidden();
    await expect(page.locator("#eye-closed")).toBeVisible();
    await page.click("#toggle-password");
    await expect(page.locator("#login-password")).toHaveAttribute("type", "password");
    await expect(page.locator("#eye-open")).toBeVisible();
    await expect(page.locator("#eye-closed")).toBeHidden();

    await page.click('#login-form button[type="submit"]');
    await expect(page.locator(".toast.error")).toBeVisible();

    await page.fill("#login-password", ADMIN_PASS);
    await page.click('#login-form button[type="submit"]');
    await expect(page.locator("#app-view")).toBeVisible();
    await expect(page.locator("#logout-btn")).toBeVisible();
    await expect(page.locator("#app-version")).toHaveText("vdev");
    await expect(page.locator("#reminders-empty")).toBeVisible();
    await expect(page.locator("#reminders-empty")).toHaveText("No reminders found.");

    await page.reload();
    await expect(page.locator("#app-view")).toBeVisible();
    await expect(page.locator("#app-version")).toHaveText("vdev");

    await page.click("#theme-toggle");
    await expect(page.locator("html")).toHaveAttribute("data-theme", "dark");
    await page.click("#lang-toggle");
    await expect(page.locator("html")).toHaveAttribute("lang", "id");
    await expect(page.locator("#schedule-btn")).toHaveText("Jadwalkan");
    await expect(page.locator(".app-footer")).toContainText("WhatsApp Reminder © 2026.");
    await expect(page.locator(".app-footer")).toContainText("Hak Cipta Dilindungi.");
    await page.click("#lang-toggle");
    await expect(page.locator("html")).toHaveAttribute("lang", "en");

    await page.click("#pick-group-btn");
    await expect(page.locator("#picker-modal")).toHaveClass(/active/);
    await page.fill("#modal-search", "Family");
    await expect(page.locator("#modal-list .modal-list-item")).toHaveCount(1);
    await page.click("#modal-list .pick-btn");
    await expect(page.locator("#target-chips .chip")).toContainText("Family Group");

    await page.route("**/api/wa/status", async (route) => {
      await route.fulfill({
        status: 200,
        contentType: "application/json",
        body: JSON.stringify({ status: "connected", number: "628111222333" }),
      });
    });
    await page.reload();
    await expect(page.locator("#unlink-wa-btn")).toContainText("628111222333");

    await page.fill("#target-wa-input", "6281234567890");
    await page.click("#add-target-btn");
    await expect(page.locator("#target-chips .chip")).toHaveCount(1);
    await page.locator("#message-container-0 .lite-content").fill("*Standup* daily ping");
    await page.fill("#recurrence", "0 9 * * *");
    await page.fill("#max-runs", "5");
    await page.click("#schedule-btn");

    await expect(page.locator("#reminders-list tr[data-id]")).toHaveCount(1);
    await expect(page.locator("#reminders-list")).toContainText("Standup daily ping");
    await expect(page.locator("#message-container-0 .lite-content")).toHaveText("");
    await expect(page.locator("#recurrence")).toHaveValue("0 9 * * *");

    const rowCheckbox = page.locator('#reminders-list input[data-action="toggle"]').first();
    await rowCheckbox.click();
    await expect(rowCheckbox).not.toBeChecked();

    await page.click('#reminders-list button[data-action="edit"]');
    await expect(page.locator("#edit-modal")).toHaveClass(/active/);
    await page.locator("#edit-message-container .lite-content").fill("Updated standup");
    await page.click("#edit-save-btn");
    await expect(page.locator("#edit-modal")).not.toHaveClass(/active/);
    await expect(page.locator("#reminders-list")).toContainText("Updated standup");

    await page.fill("#search-input", "nomatch-xyz");
    await expect(page.locator("#reminders-empty")).toBeVisible();
    await page.fill("#search-input", "");
    await expect(page.locator("#reminders-list tr[data-id]")).toHaveCount(1);

    await page.click('#reminders-list button[data-action="delete"]');
    await expect(page.locator("#delete-modal")).toHaveClass(/active/);
    await page.click("#confirm-delete-btn");
    await expect(page.locator("#reminders-empty")).toBeVisible();

    await page.click("#logout-btn");
    await expect(page.locator("#login-view")).toBeVisible();
    await expect(page.locator("#app-version")).toBeVisible();
    await expect(page.locator("#app-version")).toHaveText("vdev");
  });

  test("desktop reminder table closes at the last row and scrolls only when needed", async ({ page }) => {
    await page.setViewportSize({ width: 1280, height: 800 });
    const reminders = Array.from({ length: 20 }, (_, i) => ({
      id: String(i + 1),
      message: i === 0 ? `Long reminder\n${"A line of details\n".repeat(12)}` : `Reminder ${i + 1}`,
      scheduled_at: "2030-01-01T10:00:00Z",
      recurrence: "0 10 * * *",
      is_active: true,
    }));
    await page.route("**/api/reminders?*", async (route) => {
      const search = new URL(route.request().url()).searchParams.get("search");
      const data = search ? reminders.filter((row) => row.message.includes(search)) : reminders;
      await route.fulfill({ json: { data, total: data.length } });
    });

    await page.goto("/");
    await page.fill("#login-username", ADMIN_USER);
    await page.fill("#login-password", ADMIN_PASS);
    await page.click('#login-form button[type="submit"]');

    const wrapper = page.locator(".table-wrapper");
    const rows = page.locator("#reminders-list tr[data-id]");
    const expectFrameAtLastRow = async () => {
      await expect.poll(() => wrapper.evaluate((el) => {
        const row = el.querySelector("tbody tr:last-child");
        const border = Number.parseFloat(getComputedStyle(el).borderBottomWidth);
        return Math.abs(el.getBoundingClientRect().bottom - row.getBoundingClientRect().bottom - border);
      })).toBeLessThan(1);
    };

    const search = page.locator("#search-input");
    await search.fill("Long reminder");
    await expect(rows).toHaveCount(1);
    await expectFrameAtLastRow();
    await expect.poll(() => rows.first().locator(".cell-scroll-text").first().evaluate(
      (el) => el.scrollHeight > el.clientHeight,
    )).toBe(true);

    await search.fill("Reminder 2");
    await expect(rows).toHaveCount(2);
    await expectFrameAtLastRow();

    await search.fill("");
    await expect(rows).toHaveCount(20);
    await expect.poll(() => wrapper.evaluate((el) => el.scrollHeight > el.clientHeight)).toBe(true);
    await wrapper.evaluate((el) => { el.scrollTop = el.scrollHeight; });
    await expectFrameAtLastRow();
    await expect(wrapper.locator("thead th").first()).toBeInViewport();

    await search.fill("no matching reminders");
    await expect(page.locator("#reminders-empty")).toBeVisible();
    const emptyGap = await wrapper.evaluate((el) => {
      const empty = el.querySelector("#reminders-empty");
      return el.getBoundingClientRect().bottom - empty.getBoundingClientRect().bottom;
    });
    expect(emptyGap).toBeLessThan(4);
  });

  test("mobile layout renders full-width header actions, custom sort dropdown, and card rows without horizontal overflow", async ({
    page,
  }) => {
    await page.setViewportSize({ width: 390, height: 844 });

    await page.route("**/api/wa/status", async (route) => {
      await route.fulfill({
        status: 200,
        contentType: "application/json",
        body: JSON.stringify({ status: "connected", number: "628111222333" }),
      });
    });

    await page.goto("/");
    await page.fill("#login-username", ADMIN_USER);
    await page.fill("#login-password", ADMIN_PASS);
    await page.click('#login-form button[type="submit"]');
    await expect(page.locator("#app-view")).toBeVisible();

    const rows = [
      ["Zulu task", "0 10 * * *"],
      ["Alpha task", "0 8 * * *"],
    ];
    for (let i = 0; i < rows.length; i++) {
      const [msg, cron] = rows[i];
      await page.locator("#message-container-0 .lite-content").fill(msg);
      await page.fill("#recurrence", cron);
      await page.click("#schedule-btn");
      await expect(page.locator("#reminders-list tr[data-id]")).toHaveCount(i + 1);
      await expect(page.locator("#schedule-btn")).toBeEnabled();
    }

    await expect(page.locator("#reminders-list tr[data-id]")).toHaveCount(2);

    const sortControl = page.locator(".mobile-sort-container .custom-select-control");
    await expect(sortControl).toBeVisible();
    await expect(sortControl).toContainText("Scheduled For");
    await sortControl.click();
    await page.locator('.custom-select-option:has-text("Message")').click();
    await expect(page.locator("#reminders-list tr[data-id]").first()).toContainText("Alpha task");

    const noHorizontalOverflow = await page.evaluate(
      () => document.documentElement.scrollWidth <= window.innerWidth,
    );
    expect(noHorizontalOverflow).toBe(true);

    await page.click("#clear-all-btn");
    await page.click("#confirm-delete-btn");
    await expect(page.locator("#reminders-empty")).toBeVisible();
  });
});
