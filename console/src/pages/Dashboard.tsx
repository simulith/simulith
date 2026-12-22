import { useCallback, useEffect, useMemo, useState } from "react";
import { Link } from "react-router-dom";
import { toast } from "sonner";
import {
  ActionButton,
  ConfirmDialog,
  Notice,
  PageHeader,
  Panel,
  StatusBadge,
} from "@/components/console-ui";
import { allNav } from "@/config/nav";
import { runtimeBase } from "@/config";
import { fetchHealth, fetchStatus, postReset, postSeed } from "@/services/admin";
import {
  fetchServiceCounts,
  formatResourceCount,
  type ServiceCounts,
} from "@/services/dashboard-inventory";
import { cn } from "@/lib/utils";

export default function Dashboard() {
  const [health, setHealth] = useState<"loading" | "ok" | "error">("loading");
  const [status, setStatus] = useState<{ listen?: string; region?: string }>({});
  const [counts, setCounts] = useState<ServiceCounts>({});
  const [countsLoading, setCountsLoading] = useState(false);
  const [dialog, setDialog] = useState<"seed" | "reset" | null>(null);
  const [busy, setBusy] = useState(false);

  const services = useMemo(() => {
    return allNav.filter((item) => !["dashboard", "verify"].includes(item.key));
  }, []);

  const refresh = useCallback(
    async (showToast = false) => {
      setHealth("loading");
      try {
        const [healthRes, statusRes] = await Promise.all([fetchHealth(), fetchStatus()]);
        const ok = healthRes.status === "ok";
        setHealth(ok ? "ok" : "error");
        setStatus({ listen: statusRes.listen, region: statusRes.region });
        if (showToast) {
          toast.success("Runtime status refreshed");
        }
        if (ok) {
          setCountsLoading(true);
          try {
            setCounts(await fetchServiceCounts());
          } catch {
            setCounts({});
          } finally {
            setCountsLoading(false);
          }
        } else {
          setCounts({});
        }
      } catch (err) {
        setHealth("error");
        setCounts({});
        if (showToast) {
          toast.error(err instanceof Error ? err.message : "Failed to reach runtime");
        }
      }
    },
    [],
  );

  useEffect(() => {
    void refresh();
  }, [refresh]);

  async function runAction(action: "seed" | "reset") {
    setBusy(true);
    try {
      if (action === "seed") {
        await postSeed();
        toast.success("Default demo fixture seeded successfully");
      } else {
        await postReset();
        toast.success("Local runtime state reset");
      }
      setDialog(null);
      await refresh();
    } catch (err) {
      toast.error(err instanceof Error ? err.message : "Action failed");
    } finally {
      setBusy(false);
    }
  }

  return (
    <div className="space-y-6">
      <PageHeader
        title="Dashboard"
        description="Local runtime health and resource inventory."
        actions={
          <>
            <ActionButton
              action="create"
              disabled={busy || health !== "ok"}
              onClick={() => setDialog("seed")}
            >
              Seed demo data
            </ActionButton>
            <ActionButton
              action="reset"
              disabled={busy || health !== "ok"}
              onClick={() => setDialog("reset")}
            >
              Reset local state
            </ActionButton>
          </>
        }
      />

      <Panel
        title="Runtime status"
        actions={
          <ActionButton
            action="refresh"
            disabled={health === "loading"}
            className={cn(health === "loading" && "[&_svg]:animate-spin")}
            onClick={() => void refresh(true)}
          >
            Refresh
          </ActionButton>
        }
      >
        <div className="status-grid">
          <div>
            <span>Health</span>
            {health === "loading" ? (
              <StatusBadge tone="neutral">Checking…</StatusBadge>
            ) : health === "ok" ? (
              <StatusBadge tone="ok">Connected</StatusBadge>
            ) : (
              <StatusBadge tone="bad">Unavailable</StatusBadge>
            )}
          </div>
          <div>
            <span>AWS endpoint</span>
            <code>{runtimeBase}</code>
          </div>
          <div>
            <span>Listen</span>
            <code>{status.listen ?? "0.0.0.0:4566"}</code>
          </div>
          <div>
            <span>Region</span>
            <code>{status.region ?? "us-east-1"}</code>
          </div>
        </div>
      </Panel>

      <div className="section-heading">
        <h2>Services</h2>
        <span>{services.length} local services</span>
      </div>

      <div className="service-grid">
        {services.map((item) => {
          const Icon = item.icon;
          const count = counts[item.key];
          return (
            <Link key={item.key} to={item.to} className="service-card">
              <Icon aria-hidden="true" />
              <div>
                <strong>{item.label}</strong>
                <span>{formatResourceCount(count, countsLoading && health === "ok")}</span>
              </div>
            </Link>
          );
        })}
      </div>

      <Notice>
        Live compatibility checks stay on Verify via imported JSON. Snapshots stay on the CLI.
        Service card counts are best-effort list totals from the local runtime, not AWS Console
        inventory parity.
      </Notice>

      <ConfirmDialog
        open={dialog === "seed"}
        onOpenChange={(open) => !open && setDialog(null)}
        title="Seed demo data?"
        consequence="This replaces all current local resources with the complete demo fixture (DynamoDB tables, SQS queues, SSM parameters, Lambda functions, API Gateway, Secrets Manager)."
        confirmLabel="Seed data"
        tone="ok"
        busy={busy}
        onConfirm={() => void runAction("seed")}
      />

      <ConfirmDialog
        open={dialog === "reset"}
        onOpenChange={(open) => !open && setDialog(null)}
        title="Reset local state?"
        consequence="This permanently clears every local resource state in the running runtime (DynamoDB, SQS, SSM, S3, Lambda, API Gateway, Secrets Manager, etc.)."
        confirmLabel="Reset state"
        tone="bad"
        busy={busy}
        onConfirm={() => void runAction("reset")}
      />
    </div>
  );
}
