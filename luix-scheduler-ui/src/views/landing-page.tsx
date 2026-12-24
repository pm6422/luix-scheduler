/* luix-style-ignore: brand hero artwork uses signature Amber (#FF6B00) and Klein Blue (#0047FF) gradients */
import { useState } from "react";
import { useSearchParams } from "react-router-dom";
import { AuthErrorBanner } from "@luixtech/ui";
import { ArrowRightLinear } from "solar-icon-set";
import { LocalSignInDialog } from "@/components/local-sign-in-dialog";
import { useAuth } from "@/lib/auth-context";

const AUTH_ERROR_MESSAGES = {
  provider_unavailable:
    "The sign-in service is unavailable right now. Please try again shortly.",
};

export function LandingPage() {
  const { authMode, oidcLoginUrl, refetch } = useAuth();
  const [searchParams] = useSearchParams();
  const [loginOpen, setLoginOpen] = useState(false);
  const errorCode = searchParams.get("error");
  const isLocal = authMode === "local";

  return (
    <div className="min-h-[100svh] pt-[env(safe-area-inset-top,0px)] bg-background text-foreground antialiased flex flex-col">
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

        {/* 2. Directional Ambient Light Fields aligned with Logo Clock (Amber Top-Right / Klein Blue Bottom-Left) */}
        <div
          aria-hidden="true"
          className="pointer-events-none absolute inset-0"
          style={{
            background: [
              "radial-gradient(60% 50% at 62% 24%, rgba(255, 107, 0, 0.20) 0%, rgba(255, 107, 0, 0.08) 42%, transparent 80%)",
              "radial-gradient(75% 60% at 42% 76%, rgba(0, 71, 255, 0.24) 0%, rgba(0, 47, 167, 0.10) 44%, transparent 82%)",
            ].join(", "),
          }}
        />

        {/* 3. Backlit Brand Orbital Clock Sculpture (1:1 Logo Geometry) + Centered Title */}
        <div className="relative z-10 flex h-[clamp(300px,min(108vw,calc(100svh_-_12rem)),580px)] w-[clamp(300px,min(108vw,calc(100svh_-_12rem)),580px)] shrink-0 items-center justify-center">
          {/* Top-Right Amber Halo (#FF6B00) */}
          <div
            aria-hidden="true"
            className="pointer-events-none absolute right-2 top-2 h-1/2 w-1/2 rounded-full bg-[#FF6B00]/22 dark:bg-[#FF6B00]/32 blur-[72px] animate-pulse [animation-duration:5s]"
          />
          {/* Bottom-Left Klein Blue Halo (#0047FF) */}
          <div
            aria-hidden="true"
            className="pointer-events-none absolute bottom-2 left-2 h-2/3 w-2/3 rounded-full bg-[#0047FF]/22 dark:bg-[#0047FF]/36 blur-[76px] animate-pulse [animation-duration:6s]"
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
                id="hero-glow-crisp"
                x="-35%"
                y="-35%"
                width="170%"
                height="170%"
              >
                <feGaussianBlur stdDeviation="0.75" result="blur" />
                <feMerge>
                  <feMergeNode in="blur" />
                  <feMergeNode in="SourceGraphic" />
                </feMerge>
              </filter>

              <filter
                id="hero-bloom-soft"
                x="-50%"
                y="-50%"
                width="200%"
                height="200%"
              >
                <feGaussianBlur stdDeviation="1.4" />
              </filter>

              <linearGradient
                id="hero-blue-arc-grad"
                gradientUnits="userSpaceOnUse"
                x1="4"
                y1="36"
                x2="36"
                y2="6"
              >
                <stop offset="0%" stopColor="#0036CC" />
                <stop offset="55%" stopColor="#0047FF" />
                <stop offset="100%" stopColor="#4D82FF" />
              </linearGradient>

              <linearGradient
                id="hero-blue-surge-grad"
                gradientUnits="userSpaceOnUse"
                x1="4"
                y1="36"
                x2="36"
                y2="6"
              >
                <stop offset="0%" stopColor="#0047FF" stopOpacity="0.15" />
                <stop offset="55%" stopColor="#6EA0FF" stopOpacity="0.95" />
                <stop offset="100%" stopColor="#FFFFFF" stopOpacity="0.95" />
              </linearGradient>

              <linearGradient
                id="hero-amber-arc-grad"
                gradientUnits="userSpaceOnUse"
                x1="20"
                y1="3"
                x2="37"
                y2="16"
              >
                <stop offset="0%" stopColor="#FF6B00" />
                <stop offset="55%" stopColor="#FF8A2B" />
                <stop offset="100%" stopColor="#FFB866" />
              </linearGradient>

              <linearGradient
                id="hero-hands-grad"
                gradientUnits="userSpaceOnUse"
                x1="20"
                y1="9"
                x2="28"
                y2="25"
              >
                <stop offset="0%" stopColor="#FF9E44" stopOpacity="0.85" />
                <stop offset="50%" stopColor="#FF6B00" stopOpacity="0.95" />
                <stop offset="100%" stopColor="#FF6B00" stopOpacity="0.45" />
              </linearGradient>
            </defs>

            {/* Backlit Eclipse Core */}
            <circle
              cx="400"
              cy="400"
              r="268"
              className="fill-slate-100/85 dark:fill-[#030508]/95"
              filter="url(#hero-eclipse-feather)"
              opacity="0.96"
            />

            {/* Subtle Inner Hairline Dial Ring & Cardinal Precision Ticks */}
            <circle
              cx="400"
              cy="400"
              r="224"
              fill="none"
              stroke="#4D82FF"
              strokeWidth="1.2"
              opacity="0.16"
            />
            <g strokeWidth="2.5" strokeLinecap="round" opacity="0.35">
              <line x1="400" y1="182" x2="400" y2="200" stroke="#FF6B00" />
              <line x1="618" y1="400" x2="600" y2="400" stroke="#FF6B00" />
              <line x1="400" y1="618" x2="400" y2="600" stroke="#4D82FF" />
              <line x1="182" y1="400" x2="200" y2="400" stroke="#4D82FF" />
            </g>

            {/* Exact Logo Clock Geometry (scaled from 40x40 icon to 640x640 centered at 400,400) */}
            <g transform="translate(80, 80) scale(16)">
              {/* Clock Hands Watermark (12:00 -> Center -> 4:00) behind title */}
              <path
                d="M20 9.6 V20 L27.6 24.7"
                fill="none"
                stroke="url(#hero-hands-grad)"
                strokeWidth="1.2"
                strokeLinecap="round"
                strokeLinejoin="round"
                opacity="0.26"
              />
              <circle cx="20" cy="20" r="1.15" fill="#FF6B00" opacity="0.32" />
              <circle cx="20" cy="20" r="0.5" fill="#FFFFFF" opacity="0.55" />

              {/* Klein Blue Main Orbital Arc (3:00 clockwise to ~11:15) */}
              <path
                d="M36.8 20 A16.8 16.8 0 1 1 13.4 4.55"
                fill="none"
                stroke="#0047FF"
                strokeWidth="2.1"
                strokeLinecap="round"
                opacity="0.32"
                filter="url(#hero-bloom-soft)"
              />
              <path
                d="M36.8 20 A16.8 16.8 0 1 1 13.4 4.55"
                fill="none"
                stroke="url(#hero-blue-arc-grad)"
                strokeWidth="1.45"
                strokeLinecap="round"
                opacity="0.92"
              />
              <path
                d="M36.8 20 A16.8 16.8 0 1 1 13.4 4.55"
                pathLength={1000}
                fill="none"
                stroke="url(#hero-blue-surge-grad)"
                strokeWidth="1.55"
                strokeLinecap="round"
                strokeDasharray="190 810"
                filter="url(#hero-glow-crisp)"
              >
                <animate
                  attributeName="stroke-dashoffset"
                  from="1000"
                  to="0"
                  dur="5.5s"
                  repeatCount="indefinite"
                />
              </path>

              {/* Amber Upper-Right Cron Arc (12:00 -> ~2:20) & Chevron Arrowhead */}
              <path
                d="M20 3.2 A16.8 16.8 0 0 1 36.15 15.2"
                fill="none"
                stroke="#FF6B00"
                strokeWidth="2.1"
                strokeLinecap="round"
                opacity="0.4"
                filter="url(#hero-bloom-soft)"
              />
              <path
                d="M31.9 13.6 L36.15 15.2 L37.1 10.6"
                fill="none"
                stroke="#FF6B00"
                strokeWidth="1.8"
                strokeLinecap="round"
                strokeLinejoin="round"
                opacity="0.4"
                filter="url(#hero-bloom-soft)"
              />
              <path
                d="M20 3.2 A16.8 16.8 0 0 1 36.15 15.2"
                fill="none"
                stroke="url(#hero-amber-arc-grad)"
                strokeWidth="1.45"
                strokeLinecap="round"
              />
              <path
                d="M20 3.2 A16.8 16.8 0 0 1 36.15 15.2"
                pathLength={1000}
                fill="none"
                stroke="#FFD8A8"
                strokeWidth="1.1"
                strokeLinecap="round"
                strokeDasharray="280 720"
                opacity="0.85"
                filter="url(#hero-glow-crisp)"
              >
                <animate
                  attributeName="stroke-dashoffset"
                  from="1000"
                  to="0"
                  dur="3.6s"
                  repeatCount="indefinite"
                />
              </path>
              <path
                d="M31.9 13.6 L36.15 15.2 L37.1 10.6"
                fill="none"
                stroke="url(#hero-amber-arc-grad)"
                strokeWidth="1.25"
                strokeLinecap="round"
                strokeLinejoin="round"
              />
            </g>
          </svg>

          {/* Minimalist Centered Editorial Title Over Eclipse Core */}
          <div className="pointer-events-none relative z-10 flex flex-col items-center text-center select-none">
            <h1 className="brand-wordmark text-[clamp(2.25rem,min(9vw,7svh),3.75rem)] font-black tracking-tight leading-[1.08] text-zinc-950 dark:text-white dark:drop-shadow-[0_4px_24px_rgba(0,0,0,0.75)]">
              <span className="block">Always</span>
              <span className="block bg-gradient-to-r from-[#FF6B00] via-[#FF9E44] to-[#0047FF] dark:from-[#FF6B00] dark:via-[#FF9E44] dark:to-[#4D82FF] bg-clip-text text-transparent">
                On Time
              </span>
            </h1>
          </div>
        </div>

        {/* 4. Primary Sign-In CTA Button (Sky Trading Gradient Pill Style) */}
        <div className="relative z-20 -mt-8 sm:-mt-10 lg:-mt-11 flex flex-col items-center gap-3 text-center">
          <AuthErrorBanner
            errorCode={errorCode}
            messages={AUTH_ERROR_MESSAGES}
          />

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
