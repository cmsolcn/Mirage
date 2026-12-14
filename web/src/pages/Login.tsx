import { createSignal } from "solid-js";
import { ApiError, authAPI } from "../api";
import { t } from "../i18n";

/** Login 是 P6 鉴权开启时的登录表单（design §16.10）。 */
export default function Login(props: { onLoggedIn: (user: string) => void }) {
  const [username, setUsername] = createSignal("");
  const [password, setPassword] = createSignal("");
  const [totp, setTotp] = createSignal("");
  const [error, setError] = createSignal("");
  const [submitting, setSubmitting] = createSignal(false);

  const submit = (event: Event) => {
    event.preventDefault();
    if (submitting()) return;
    setError("");
    setSubmitting(true);
    authAPI
      .login(username().trim(), password(), totp().trim())
      .then((session) => props.onLoggedIn(session.user))
      .catch((e: unknown) => {
        if (e instanceof ApiError && e.status === 429) setError(t("login.throttled"));
        else if (e instanceof ApiError && e.status === 401) setError(t("login.failed"));
        else setError(String(e));
      })
      .finally(() => setSubmitting(false));
  };

  return (
    <div class="login-wrap">
      <form class="login-card" onSubmit={submit}>
        <h1 class="login-title">{t("login.title")}</h1>
        <p class="muted small">{t("login.subtitle")}</p>
        <label class="login-field">
          <span>{t("login.username")}</span>
          <input class="input" autocomplete="username" value={username()} onInput={(e) => setUsername(e.currentTarget.value)} required />
        </label>
        <label class="login-field">
          <span>{t("login.password")}</span>
          <input
            class="input"
            type="password"
            autocomplete="current-password"
            value={password()}
            onInput={(e) => setPassword(e.currentTarget.value)}
            required
          />
        </label>
        <label class="login-field">
          <span>{t("login.totp")}</span>
          <input class="input" inputmode="numeric" autocomplete="one-time-code" value={totp()} onInput={(e) => setTotp(e.currentTarget.value)} />
        </label>
        {error() && (
          <div class="login-error" role="alert">
            {error()}
          </div>
        )}
        <button class="btn btn-primary login-submit" type="submit" disabled={submitting()}>
          {submitting() ? t("login.submitting") : t("login.submit")}
        </button>
      </form>
    </div>
  );
}
