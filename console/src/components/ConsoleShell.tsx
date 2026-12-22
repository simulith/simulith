import React, { useCallback, useEffect, useMemo, useState } from "react";
import { NavLink, useLocation } from "react-router-dom";
import { Menu, RefreshCw, Search } from "lucide-react";
import { toast } from "sonner";
import { Button } from "@/components/ui/button";
import { Input } from "@/components/ui/input";
import {
  Tooltip,
  TooltipContent,
  TooltipProvider,
  TooltipTrigger,
} from "@/components/ui/tooltip";
import { Toaster } from "@/components/ui/sonner";
import { StatusBadge } from "@/components/console-ui";
import { navGroups, getNavItemByPath } from "@/config/nav";
import { awsRegion, runtimeBase, supportMailto } from "@/config";

export interface ConsoleShellProps {
  children?: React.ReactNode;
}

export function ConsoleShell({ children }: ConsoleShellProps) {
  const location = useLocation();
  const [filter, setFilter] = useState("");
  const [mobileOpen, setMobileOpen] = useState(false);
  const [refreshing, setRefreshing] = useState(false);
  const [connected, setConnected] = useState<boolean | null>(null);

  const activeItem = useMemo(() => {
    return getNavItemByPath(location.pathname);
  }, [location.pathname]);

  const checkHealth = useCallback(async () => {
    try {
      const res = await fetch(`${runtimeBase}/health`, {
        headers: { Accept: "application/json" },
      });
      if (res.ok) {
        setConnected(true);
      } else {
        setConnected(false);
      }
    } catch {
      setConnected(false);
    }
  }, []);

  useEffect(() => {
    checkHealth();
    const interval = setInterval(checkHealth, 10000);
    return () => clearInterval(interval);
  }, [checkHealth]);

  const handleRefresh = async () => {
    setRefreshing(true);
    await checkHealth();
    setTimeout(() => {
      setRefreshing(false);
      toast.success("State refreshed");
    }, 450);
  };

  const filteredGroups = useMemo(() => {
    const q = filter.trim().toLowerCase();
    if (!q) return navGroups;
    return navGroups
      .map((group) => ({
        ...group,
        items: group.items.filter((item) => item.label.toLowerCase().includes(q)),
      }))
      .filter((group) => group.items.length > 0);
  }, [filter]);

  return (
    <TooltipProvider>
      <div className="console-frame">
        {/* Sidebar */}
        <aside className={mobileOpen ? "sidebar mobile-open" : "sidebar"}>
          <div className="brand">
            <div className="brand-mark">S</div>
            <div className="brand-copy">
              <strong>Simulith</strong>
              <span>Console</span>
            </div>
          </div>

          <div className="sidebar-search">
            <Search aria-hidden="true" />
            <Input
              value={filter}
              onChange={(e) => setFilter(e.target.value)}
              placeholder="Filter services"
              aria-label="Filter services"
            />
          </div>

          <nav>
            {filteredGroups.map((group) => (
              <div className="nav-group" key={group.label}>
                <span className="nav-label">{group.label}</span>
                {group.items.map((item) => {
                  const Icon = item.icon;
                  const isUnsupported = Boolean(item.unsupported);
                  return (
                    <div className="nav-item-slot" key={item.key}>
                      <Tooltip>
                        <TooltipTrigger asChild>
                          <NavLink
                            to={item.to}
                            end={item.to === "/"}
                            onClick={() => setMobileOpen(false)}
                            className={({ isActive }) =>
                              isActive
                                ? "nav-item active"
                                : isUnsupported
                                ? "nav-item opacity-60 hover:opacity-100"
                                : "nav-item"
                            }
                          >
                            <Icon
                              aria-hidden="true"
                              className="nav-item-icon"
                              size={15}
                              strokeWidth={1.75}
                            />
                            <span>{item.label}</span>
                            {isUnsupported && (
                              <span className="ml-auto text-[10px] px-1.5 py-0.2 rounded bg-amber-500/10 text-amber-400 border border-amber-500/20 font-medium">
                                N/A
                              </span>
                            )}
                          </NavLink>
                        </TooltipTrigger>
                        <TooltipContent side="right" className="rail-tip">
                          {item.unsupportedHint ? `${item.label} (${item.unsupportedHint})` : item.label}
                        </TooltipContent>
                      </Tooltip>
                    </div>
                  );
                })}
              </div>
            ))}
          </nav>
        </aside>

        {/* Workspace */}
        <div className="workspace">
          <header className="topbar">
            <Button
              variant="ghost"
              size="icon"
              className="menu-button"
              aria-label="Toggle navigation"
              onClick={() => setMobileOpen((open) => !open)}
            >
              <Menu aria-hidden="true" />
            </Button>

            <strong>{activeItem?.label ?? "Console"}</strong>

            <div className="top-meta">
              <StatusBadge tone={connected ? "ok" : connected === false ? "warn" : "neutral"}>
                {connected ? "Connected" : connected === false ? "Disconnected" : "Checking..."}
              </StatusBadge>
              <span className="chip">{awsRegion}</span>
              <code>/runtime</code>
              <Button
                variant="ghost"
                size="sm"
                onClick={handleRefresh}
                disabled={refreshing}
                title="Refresh runtime health"
              >
                <RefreshCw
                  aria-hidden="true"
                  className={refreshing ? "spin h-3.5 w-3.5 mr-1" : "h-3.5 w-3.5 mr-1"}
                />
                Refresh
              </Button>
            </div>
          </header>

          <main className="console-main">
            {children}
            <footer className="console-footer">
              Snapshot save/restore is CLI-only (<code>simulith snapshot</code>).{" "}
              <a href={supportMailto()}>Support & Feedback</a>
            </footer>
          </main>
        </div>

        {/* Mobile backdrop */}
        {mobileOpen && (
          <button
            type="button"
            className="sidebar-backdrop"
            aria-label="Close navigation"
            onClick={() => setMobileOpen(false)}
          />
        )}

        <Toaster position="bottom-right" theme="dark" />
      </div>
    </TooltipProvider>
  );
}
