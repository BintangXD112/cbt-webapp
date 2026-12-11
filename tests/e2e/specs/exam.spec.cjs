const { expect, test } = require('@playwright/test');

const password = 'Synthetic-test-pass-42!';
const attemptUrl = /\/attempts\/[0-9a-f-]+$/;

async function login(page, username) {
  await page.goto('/login');
  await page.getByLabel('Nama pengguna').fill(username);
  await page.getByLabel('Kata sandi', { exact: true }).fill(password);
  await page.getByRole('button', { name: 'Masuk', exact: true }).click();
}

async function openQuestion(page, kind) {
  const question = page.getByText('Fixture ' + kind, { exact: true });
  await expect(page.getByText(/Fixture (choice|essay)/)).toBeVisible();
  if (!(await question.isVisible())) {
    const next = page.getByRole('button', { name: 'Berikutnya' });
    await ((await next.isVisible()) ? next : page.getByRole('button', { name: 'Sebelumnya' })).click();
  }
  await expect(question).toBeVisible();
}

function responseFor(page, method, route) {
  return page.waitForResponse(response =>
    response.request().method() === method && route.test(new URL(response.url()).pathname));
}

test('student resumes saved work, submits, and the owning teacher grades the essay', async ({ page, browser }) => {
  await login(page, 'fixture-student-001');
  await expect(page).toHaveURL(/\/exams$/);
  await page.getByRole('button', { name: 'Mulai ujian' }).click();
  await page.getByRole('dialog').getByRole('button', { name: 'Mulai sekarang' }).click();
  await expect(page).toHaveURL(attemptUrl);
  const attempt = page.url();
  await openQuestion(page, 'choice');

  const saved = responseFor(page, 'PUT', /\/answers\//);
  await page.getByRole('radio', { name: /Fixture correct/ }).check();
  expect((await saved).status()).toBe(200);
  const reviewed = responseFor(page, 'PUT', /\/review$/);
  await page.getByRole('button', { name: 'Tandai soal' }).click();
  expect((await reviewed).status()).toBe(200);

  await page.goto('/exams');
  await page.getByRole('button', { name: 'Lanjutkan ujian' }).click();
  await page.getByRole('dialog').getByRole('button', { name: 'Lanjutkan', exact: true }).click();
  await expect(page).toHaveURL(attempt);
  await openQuestion(page, 'choice');
  await expect(page.getByRole('radio', { name: /Fixture correct/ })).toBeChecked();
  await expect(page.getByRole('button', { name: 'Hapus penanda' })).toBeVisible();

  await openQuestion(page, 'essay');
  const essaySaved = responseFor(page, 'PUT', /\/answers\//);
  await page.getByRole('textbox', { name: 'Jawaban Anda' }).fill('Browser fixture essay answer');
  expect((await essaySaved).status()).toBe(200);
  await page.getByRole('button', { name: 'Kirim jawaban', exact: true }).click();
  const submitted = responseFor(page, 'POST', /\/submit$/);
  await page.getByRole('dialog').getByRole('button', { name: 'Kirim jawaban', exact: true }).click();
  expect((await submitted).status()).toBe(200);
  await expect(page.getByText('Jawaban yang tersimpan sudah diterima oleh server.')).toBeVisible();

  const teacher = await browser.newPage();
  try {
    await login(teacher, 'fixture-owner');
    await expect(teacher).toHaveURL(/\/dashboard$/);
    await teacher.goto('/grading');
    await teacher.getByRole('button', { name: /Buka jawaban/ }).click();
    await expect(teacher.getByText('Browser fixture essay answer')).toBeVisible();
    await teacher.getByRole('spinbutton', { name: 'Nilai' }).fill('4');
    const graded = responseFor(teacher, 'PUT', /\/grading\/attempts\//);
    await teacher.getByRole('button', { name: 'Tetapkan nilai' }).click();
    const response = await graded;
    expect(response.status()).toBe(200);
    expect((await response.json()).data).toMatchObject({ score: 6, status: 'graded' });
  } finally {
    await teacher.close();
  }
});

test('a mobile exam can recover a version conflict without overwriting the saved answer', async ({ page, context }) => {
  await page.setViewportSize({ width: 390, height: 844 });
  await login(page, 'fixture-student-002');
  await expect(page).toHaveURL(/\/exams$/);
  await page.getByRole('button', { name: 'Mulai ujian' }).click();
  await page.getByRole('dialog').getByRole('button', { name: 'Mulai sekarang' }).click();
  await expect(page).toHaveURL(attemptUrl);
  await openQuestion(page, 'choice');
  expect(await page.locator('body').evaluate(body => body.scrollWidth)).toBeLessThanOrEqual(390);

  const other = await context.newPage();
  try {
    await other.goto(page.url());
    await openQuestion(other, 'choice');
    const saved = responseFor(other, 'PUT', /\/answers\//);
    await other.getByRole('radio', { name: /Fixture correct/ }).check();
    expect((await saved).status()).toBe(200);

    const conflict = responseFor(page, 'PUT', /\/answers\//);
    await page.getByRole('radio', { name: /Fixture distractor/ }).check();
    expect((await conflict).status()).toBe(409);
    await page.getByRole('button', { name: 'Gunakan jawaban server' }).click();
    await expect(page.getByRole('radio', { name: /Fixture correct/ })).toBeChecked();
    await expect(page.getByRole('button', { name: 'Gunakan jawaban server' })).toBeHidden();
  } finally {
    await other.close();
  }
});
