import { useState, type FormEvent } from "react";
import { Button, Field, Input } from "@snowztech/ui";
import { api } from "../api";

export function AuthPage({ setup, onDone }: { setup: boolean; onDone: (email: string) => void }) {
  const [email, setEmail] = useState("");
  const [password, setPassword] = useState("");
  const [error, setError] = useState<string>();
  const [busy, setBusy] = useState(false);

  async function submit(e: FormEvent) {
    e.preventDefault();
    setBusy(true);
    setError(undefined);
    try {
      await api("POST", setup ? "/setup" : "/login", { email, password });
      onDone(email.trim().toLowerCase());
    } catch (err) {
      setError((err as Error).message);
      setBusy(false);
    }
  }

  return (
    <main className="pb-auth">
      <form className="pb-auth-card" onSubmit={submit}>
        <img src="/logo-dark.svg" alt="" className="pb-auth-logo pb-only-dark" />
        <img src="/logo-light.svg" alt="" className="pb-auth-logo pb-only-light" />
        <h1>{setup ? "Welcome to PingBuddy" : "Sign in to PingBuddy"}</h1>
        <p className="pb-muted">
          {setup ? "Create the account you'll sign in with. You only do this once." : "Your monitors are waiting."}
        </p>
        <Field label="Email" htmlFor="email">
          <Input id="email" type="email" autoComplete="email" value={email} onChange={(e) => setEmail(e.target.value)} required autoFocus />
        </Field>
        <Field label="Password" htmlFor="password" hint={setup ? "At least 8 characters." : undefined}>
          <Input
            id="password"
            type="password"
            autoComplete={setup ? "new-password" : "current-password"}
            minLength={setup ? 8 : undefined}
            value={password}
            onChange={(e) => setPassword(e.target.value)}
            required
          />
        </Field>
        {error && <p className="pb-form-error" role="alert">{error}</p>}
        <Button variant="primary" size="lg" type="submit" disabled={busy}>
          {busy ? "One moment…" : setup ? "Create account" : "Sign in"}
        </Button>
        {!setup && (
          <p className="pb-muted pb-auth-foot">
            Forgot your password? Run <code>pingbuddy reset-password</code> on the server.
          </p>
        )}
      </form>
    </main>
  );
}
