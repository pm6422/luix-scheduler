/* luix-style-ignore: brand hero artwork uses signature Amber (#FF6B00) and Klein Blue (#0047FF) gradients */
import { useState } from "react";
import { useSearchParams } from "react-router-dom";
import { AuthErrorBanner } from "@luixtech/ui";
import { ArrowRightLinear } from "solar-icon-set";
import { LocalSignInDialog } from "@/components/local-sign-in-dialog";
import { useAuth } from "@/lib/auth-context";

export function LandingPage() {
  const { authMode, oidcLoginUrl, refetch } = useAuth();
  const [searchParams] = useSearchParams();
  const [loginOpen, setLoginOpen] = useState(false);
  const errorCode = searchParams.get("error");
  const isLocal = authMode === "local";

  return (
    <div className="min-h-[100svh] bg-background text-foreground antialiased flex flex-col">
      {/* Minimal Top Bar */}
      <header className="relative z-20 w-full max-w-6xl mx-auto px-4 sm:px-6 h-16 flex items-center justify-between gap-2 sm:gap-3">
        <a
          href="/"
          aria-label="Luix Scheduler"
          className="group inline-flex items-center min-w-0 transition-opacity hover:opacity-90"
        >
          <img
            src="/images/logo-with-text.svg"
            alt="Luix Scheduler"
            className="h-5 sm:h-7 w-auto max-w-full select-none"
          />
        </a>

        {isLocal ? (
          <button
            type="button"
            onClick={() => setLoginOpen(true)}
            className="inline-flex h-8 sm:h-9 shrink-0 whitespace-nowrap items-center justify-center rounded-full bg-secondary/80 px-3.5 sm:px-4 text-xs font-semibold tracking-tight text-secondary-foreground backdrop-blur-md transition-all duration-200 hover:bg-secondary active:scale-95 cursor-pointer"
          >
            Sign In
          </button>
        ) : (
          <a
            href={oidcLoginUrl}
            className="inline-flex h-8 sm:h-9 shrink-0 whitespace-nowrap items-center justify-center rounded-full bg-secondary/80 px-3.5 sm:px-4 text-xs font-semibold tracking-tight text-secondary-foreground backdrop-blur-md transition-all duration-200 hover:bg-secondary active:scale-95"
          >
            Sign In
          </a>
        )}
      </header>

      {/* Main Guest Hero Stage */}
      <main className="relative flex-1 flex flex-col items-center justify-center overflow-hidden px-4 py-6 sm:py-10">
        {/* 1. Subtle Architectural Dot-Matrix Canvas */}
        <div
          aria-hidden="true"
          className="pointer-events-none absolute inset-0 bg-[radial-gradient(#cbd5e1_1px,transparent_1px)] dark:bg-[radial-gradient(rgba(255,255,255,0.09)_1px,transparent_1px)] [background-size:24px_24px] [mask-image:radial-gradient(ellipse_75%_65%_at_50%_46%,#000_25%,transparent_100%)]"
        />

        {/* 2. Atmospheric Dual-Hemisphere Ambient Light Fields (Amber Top / Klein Blue Bottom) */}
        <div
          aria-hidden="true"
          className="pointer-events-none absolute inset-0"
          style={{
            background: [
              "radial-gradient(85% 55% at 50% 20%, rgba(255, 107, 0, 0.18) 0%, rgba(255, 107, 0, 0.08) 40%, transparent 80%)",
              "radial-gradient(85% 55% at 50% 82%, rgba(0, 71, 255, 0.22) 0%, rgba(0, 47, 167, 0.10) 40%, transparent 80%)",
            ].join(", "),
          }}
        />

        {/* 3. Backlit Brand Orbital Eclipse Sculpture + Centered Editorial Content */}
        <div className="relative z-10 flex h-[min(108vw,440px)] w-[min(108vw,440px)] sm:h-[540px] sm:w-[540px] lg:h-[580px] lg:w-[580px] shrink-0 items-center justify-center">
          {/* Top Amber Halo (#FF6B00) */}
          <div
            aria-hidden="true"
            className="pointer-events-none absolute inset-x-8 top-4 h-1/2 rounded-t-full bg-[#FF6B00]/22 dark:bg-[#FF6B00]/30 blur-[72px] animate-pulse [animation-duration:5s]"
          />
          {/* Bottom Klein Blue Halo (#0047FF) */}
          <div
            aria-hidden="true"
            className="pointer-events-none absolute inset-x-8 bottom-4 h-1/2 rounded-b-full bg-[#0047FF]/22 dark:bg-[#0047FF]/35 blur-[72px] animate-pulse [animation-duration:6s]"
          />

          <svg
            aria-hidden="true"
            viewBox="0 0 800 800"
            className="pointer-events-none absolute inset-0 h-full w-full select-none overflow-visible"
          >
            <defs>
              <filter
                id="hero-eclipse-feather"
                x="-15%"
                y="-15%"
                width="130%"
                height="130%"
              >
                <feGaussianBlur stdDeviation="6" />
              </filter>

              <filter
                id="hero-orbit-glow"
                x="-30%"
                y="-30%"
                width="160%"
                height="160%"
              >
                <feGaussianBlur stdDeviation="8" result="blur" />
                <feMerge>
                  <feMergeNode in="blur" />
                  <feMergeNode in="SourceGraphic" />
                </feMerge>
              </filter>

              <linearGradient
                id="hero-amber-rim"
                x1="0%"
                y1="0%"
                x2="100%"
                y2="0%"
              >
                <stop offset="0%" stopColor="#FF6B00" stopOpacity="0" />
                <stop offset="25%" stopColor="#FF6B00" stopOpacity="0.65" />
                <stop offset="50%" stopColor="#FF9E44" stopOpacity="0.95" />
                <stop offset="75%" stopColor="#FF6B00" stopOpacity="0.65" />
                <stop offset="100%" stopColor="#FF6B00" stopOpacity="0" />
              </linearGradient>

              <linearGradient
                id="hero-blue-rim"
                x1="0%"
                y1="0%"
                x2="100%"
                y2="0%"
              >
                <stop offset="0%" stopColor="#0047FF" stopOpacity="0" />
                <stop offset="25%" stopColor="#0047FF" stopOpacity="0.65" />
                <stop offset="50%" stopColor="#4D82FF" stopOpacity="0.95" />
                <stop offset="75%" stopColor="#0047FF" stopOpacity="0.65" />
                <stop offset="100%" stopColor="#0047FF" stopOpacity="0" />
              </linearGradient>

              <linearGradient
                id="hero-orbit-stroke"
                x1="120"
                y1="680"
                x2="680"
                y2="120"
                gradientUnits="userSpaceOnUse"
              >
                <stop offset="0%" stopColor="#0047FF" stopOpacity="0.2" />
                <stop offset="50%" stopColor="#4D82FF" stopOpacity="0.85" />
                <stop offset="100%" stopColor="#FF6B00" stopOpacity="1" />
              </linearGradient>
            </defs>

            {/* Outer Luminous Rim Arcs */}
            <path
              d="M 120 400 A 280 280 0 0 1 680 400"
              fill="none"
              stroke="url(#hero-amber-rim)"
              strokeWidth="3.2"
              opacity="0.85"
            />
            <path
              d="M 120 400 A 280 280 0 0 0 680 400"
              fill="none"
              stroke="url(#hero-blue-rim)"
              strokeWidth="3.2"
              opacity="0.85"
            />

            {/* Backlit Eclipse Core */}
            <circle
              cx="400"
              cy="400"
              r="274"
              className="fill-slate-100/85 dark:fill-[#030508]/95"
              filter="url(#hero-eclipse-feather)"
              opacity="0.96"
            />

            {/* Precision Dial Ticks */}
            <g strokeWidth="3" strokeLinecap="round">
              <line x1="400" y1="146" x2="400" y2="168" stroke="#FF6B00" strokeOpacity="0.55" />
              <line x1="654" y1="400" x2="632" y2="400" stroke="#FF6B00" strokeOpacity="0.4" />
              <line x1="400" y1="654" x2="400" y2="632" stroke="#4D82FF" strokeOpacity="0.55" />
              <line x1="146" y1="400" x2="168" y2="400" stroke="#4D82FF" strokeOpacity="0.4" />
            </g>

            {/* Faint Base Orbital Track */}
            <circle
              cx="400"
              cy="400"
              r="254"
              fill="none"
              stroke="#4D82FF"
              strokeWidth="2"
              opacity="0.16"
            />

            {/* Animated Travelling Orbital Surge */}
            <circle
              cx="400"
              cy="400"
              r="254"
              pathLength={1000}
              fill="none"
              stroke="url(#hero-orbit-stroke)"
              strokeWidth="5"
              strokeLinecap="round"
              strokeDasharray="210 790"
              filter="url(#hero-orbit-glow)"
            >
              <animate
                attributeName="stroke-dashoffset"
                from="1000"
                to="0"
                dur="5.5s"
                repeatCount="indefinite"
              />
            </circle>

            {/* Trigger Pulse Node at 1:30 (Amber Orange) */}
            <circle cx="580" cy="220" r="22" fill="#FF6B00" fillOpacity="0.18">
              <animate
                attributeName="r"
                values="16;26;16"
                dur="3s"
                repeatCount="indefinite"
              />
              <animate
                attributeName="fill-opacity"
                values="0.28;0.08;0.28"
                dur="3s"
                repeatCount="indefinite"
              />
            </circle>
            <circle cx="580" cy="220" r="7" fill="#FF6B00" />
            <circle cx="580" cy="220" r="2.8" fill="#FFFFFF" />
          </svg>

          {/* Centered Editorial Copy Over Eclipse Core */}
          <div className="relative z-10 flex max-w-[260px] sm:max-w-[360px] lg:max-w-[400px] flex-col items-center text-center space-y-4 sm:space-y-5 px-2">
            <div className="inline-flex items-center gap-2 rounded-full bg-card/80 border border-border/80 px-3.5 py-1 text-[11px] font-medium tracking-wide text-muted-foreground backdrop-blur-md">
              <span className="w-1.5 h-1.5 rounded-full bg-[#FF6B00] animate-pulse" />
              <span className="brand-wordmark uppercase tracking-[0.14em] text-[10px]">
                Luix Scheduler
              </span>
            </div>

            <h1 className="brand-wordmark text-3xl sm:text-5xl lg:text-[56px] font-black tracking-tight text-zinc-950 dark:text-white leading-[1.08] select-none">
              <span>Schedule </span>
              <span className="bg-gradient-to-r from-[#FF6B00] via-[#FF9E44] to-[#0047FF] dark:from-[#FF6B00] dark:via-[#FF9E44] dark:to-[#4D82FF] bg-clip-text text-transparent">
                On Time
              </span>
            </h1>

            <p className="text-xs sm:text-sm leading-relaxed text-muted-foreground">
              Lightweight universal task scheduling with encrypted credentials,
              async callbacks, and instant Ntfy alerts.
            </p>
          </div>
        </div>

        {/* 4. Primary Sign-In CTA Button (Sky Trading Gradient Pill Style) */}
        <div className="relative z-20 -mt-8 sm:-mt-10 lg:-mt-11 flex flex-col items-center gap-3 text-center">
          <AuthErrorBanner errorCode={errorCode} />

          {isLocal ? (
            <button
              type="button"
              onClick={() => setLoginOpen(true)}
              className="group relative inline-flex rounded-full p-px bg-gradient-to-r from-[#FF6B00] via-zinc-400/40 to-[#0047FF] dark:from-[#FF6B00]/85 dark:via-white/30 dark:to-[#0047FF]/85 shadow-[0_16px_36px_-6px_rgba(15,23,42,0.22),0_0_28px_-4px_rgba(255,107,0,0.25)] dark:shadow-[0_18px_40px_-6px_rgba(0,0,0,0.9),0_0_32px_-4px_rgba(0,71,255,0.35)] hover:scale-[1.03] active:scale-[0.97] transition-all duration-300 cursor-pointer"
            >
              <span className="relative flex h-12 sm:h-13 items-center justify-center gap-3 rounded-full bg-zinc-950 hover:bg-zinc-900 dark:bg-[#070a10]/95 dark:hover:bg-[#0b1018] px-8 sm:px-10 text-white backdrop-blur-2xl transition-colors duration-300">
                <span className="text-sm sm:text-base font-black tracking-tight">
                  Sign In to Start
                </span>
                <ArrowRightLinear
                  size={18}
                  className="text-[#FF6B00] transition-transform duration-200 group-hover:translate-x-1"
                />
              </span>
            </button>
          ) : (
            <a
              href={oidcLoginUrl}
              className="group relative inline-flex rounded-full p-px bg-gradient-to-r from-[#FF6B00] via-zinc-400/40 to-[#0047FF] dark:from-[#FF6B00]/85 dark:via-white/30 dark:to-[#0047FF]/85 shadow-[0_16px_36px_-6px_rgba(15,23,42,0.22),0_0_28px_-4px_rgba(255,107,0,0.25)] dark:shadow-[0_18px_40px_-6px_rgba(0,0,0,0.9),0_0_32px_-4px_rgba(0,71,255,0.35)] hover:scale-[1.03] active:scale-[0.97] transition-all duration-300"
            >
              <span className="relative flex h-12 sm:h-13 items-center justify-center gap-3 rounded-full bg-zinc-950 hover:bg-zinc-900 dark:bg-[#070a10]/95 dark:hover:bg-[#0b1018] px-8 sm:px-10 text-white backdrop-blur-2xl transition-colors duration-300">
                <span className="text-sm sm:text-base font-black tracking-tight">
                  Sign In to Start
                </span>
                <ArrowRightLinear
                  size={18}
                  className="text-[#FF6B00] transition-transform duration-200 group-hover:translate-x-1"
                />
              </span>
            </a>
          )}
        </div>
      </main>

      {isLocal && (
        <LocalSignInDialog
          open={loginOpen}
          onOpenChange={setLoginOpen}
          onSuccess={refetch}
        />
      )}

      {/* Footer aligned with Sky Trading (without Terms & Privacy) */}
      <footer className="relative z-10 mt-auto w-full max-w-6xl mx-auto px-4 sm:px-6 py-4">
        <div className="flex items-center justify-center sm:justify-end">
          <div className="flex items-center gap-2 text-xs text-muted-foreground">
            <p>© 2026 Luix Scheduler</p>
            <span className="opacity-40 font-mono scale-[0.85] origin-left">
              v1.0.0
            </span>
          </div>
        </div>
      </footer>
    </div>
  );
}
