/* luix-style-ignore: brand hero artwork uses signature Amber (#FF6B00) and Klein Blue (#0047FF) gradients */
import { useState } from "react";
import { useSearchParams } from "react-router-dom";
import {
  AuthErrorBanner,
  LocalSignInDialog,
  LUIXTECH_PORTAL_URL,
  LuixTechLogo,
  signInUrl,
} from "@luixtech/ui";
import { ArrowRightIcon as ArrowRightLinear } from "@solar-icons/react/linear";
import { authApi } from "@/lib/api";
import { useAuth } from "@/lib/auth-context";

const AUTH_ERROR_MESSAGES = {
  access_denied:
    "Your account has no access to this application. Please contact an administrator.",
  provider_unavailable:
    "The sign-in service is unavailable right now. Please try again shortly.",
};

export function LandingPage() {
  const { config, refetch } = useAuth();
  const [searchParams] = useSearchParams();
  const [loginOpen, setLoginOpen] = useState(false);
  const errorCode = searchParams.get("error");
  const isLocal = config.mode === "local";

  return (
    <div className="relative min-h-[100svh] overflow-hidden pt-[env(safe-area-inset-top,0px)] bg-background text-foreground antialiased flex flex-col">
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
            href={signInUrl(config.oidcLoginUrl ?? "", errorCode)}
            className="inline-flex h-8 sm:h-9 shrink-0 whitespace-nowrap items-center justify-center rounded-full bg-secondary/80 px-3.5 sm:px-4 text-xs font-semibold tracking-tight text-secondary-foreground backdrop-blur-md transition-all duration-200 hover:bg-secondary active:scale-95"
          >
            Sign In
          </a>
        )}
      </header>

      {/* Main Guest Hero Stage */}
      <main className="relative z-10 flex-1 flex flex-col items-center justify-center px-4 py-6 sm:py-10">
        {/* 3. Unobstructed Vertical Stack: Beveled Chrono Ring + Headline + CTA */}
        <div className="relative z-10 flex flex-col items-center gap-6 sm:gap-7">
          {/* Unobstructed Concept A (Beveled Chrono Ring) Sculpture */}
          <div className="relative flex items-center justify-center w-[min(64vw,240px)] h-[min(64vw,240px)] sm:w-[276px] sm:h-[276px] lg:w-[304px] lg:h-[304px] shrink-0">
            {/* Top-Right Amber Halo (#FF6B00) */}
            <div
              aria-hidden="true"
              className="pointer-events-none absolute right-2 top-2 h-1/2 w-1/2 rounded-full bg-[#FF6B00]/22 dark:bg-[#FF6B00]/32 blur-[58px] animate-pulse [animation-duration:5s]"
            />
            {/* Bottom-Left Klein Blue Halo (#0047FF) */}
            <div
              aria-hidden="true"
              className="pointer-events-none absolute bottom-2 left-2 h-2/3 w-2/3 rounded-full bg-[#0047FF]/22 dark:bg-[#0047FF]/36 blur-[62px] animate-pulse [animation-duration:6s]"
            />

            <svg
              aria-hidden="true"
              viewBox="36 36 440 440"
              className="pointer-events-none relative h-full w-full select-none overflow-visible"
            >
              <defs>
                <linearGradient
                  id="sched-hero-blue-out"
                  x1="60"
                  y1="450"
                  x2="420"
                  y2="90"
                  gradientUnits="userSpaceOnUse"
                >
                  <stop offset="0%" stopColor="#0033B8" />
                  <stop offset="50%" stopColor="#1E66FF" />
                  <stop offset="100%" stopColor="#70A5FF" />
                </linearGradient>
                <linearGradient
                  id="sched-hero-blue-in"
                  x1="90"
                  y1="120"
                  x2="410"
                  y2="430"
                  gradientUnits="userSpaceOnUse"
                >
                  <stop offset="0%" stopColor="#0047FF" />
                  <stop offset="55%" stopColor="#002CA3" />
                  <stop offset="100%" stopColor="#001966" />
                </linearGradient>
                <linearGradient
                  id="sched-hero-amber-out"
                  x1="256"
                  y1="54"
                  x2="448"
                  y2="236"
                  gradientUnits="userSpaceOnUse"
                >
                  <stop offset="0%" stopColor="#FFC26B" />
                  <stop offset="48%" stopColor="#FF881E" />
                  <stop offset="100%" stopColor="#FF5A00" />
                </linearGradient>
                <linearGradient
                  id="sched-hero-amber-in"
                  x1="256"
                  y1="90"
                  x2="426"
                  y2="246"
                  gradientUnits="userSpaceOnUse"
                >
                  <stop offset="0%" stopColor="#FF7812" />
                  <stop offset="55%" stopColor="#DE4D00" />
                  <stop offset="100%" stopColor="#9E3100" />
                </linearGradient>
                <linearGradient
                  id="sched-hero-hand-hi"
                  x1="230"
                  y1="125"
                  x2="340"
                  y2="305"
                  gradientUnits="userSpaceOnUse"
                >
                  <stop offset="0%" stopColor="#FFC878" />
                  <stop offset="52%" stopColor="#FF841A" />
                  <stop offset="100%" stopColor="#FF6B00" />
                </linearGradient>
                <linearGradient
                  id="sched-hero-hand-lo"
                  x1="256"
                  y1="135"
                  x2="355"
                  y2="315"
                  gradientUnits="userSpaceOnUse"
                >
                  <stop offset="0%" stopColor="#FF6B00" />
                  <stop offset="60%" stopColor="#D44800" />
                  <stop offset="100%" stopColor="#942B00" />
                </linearGradient>
                <radialGradient
                  id="sched-hero-pivot"
                  cx="38%"
                  cy="34%"
                  r="66%"
                >
                  <stop offset="0%" stopColor="#FFFFFF" />
                  <stop offset="68%" stopColor="#F2F6FF" />
                  <stop offset="100%" stopColor="#C8D8F5" />
                </radialGradient>

                <linearGradient
                  id="sched-hero-blue-beam"
                  x1="92"
                  y1="420"
                  x2="410"
                  y2="114"
                  gradientUnits="userSpaceOnUse"
                >
                  <stop offset="0%" stopColor="#4D82FF" stopOpacity="0.15" />
                  <stop offset="55%" stopColor="#A6C8FF" stopOpacity="0.92" />
                  <stop offset="100%" stopColor="#FFFFFF" stopOpacity="1" />
                </linearGradient>

                <clipPath id="sched-hero-blue-clip">
                  <path d="M 440.18,323.04 A 196.00 196.00 0 1 1 158.00,86.26 A 32.00 32.00 0 0 1 190.00,141.68 A 132.00 132.00 0 1 0 380.04,301.15 A 32.00 32.00 0 0 1 440.18,323.04 Z" />
                </clipPath>
                <clipPath id="sched-hero-amber-clip">
                  <path d="M 279.89,61.46 A 196.00 196.00 0 0 1 418.49,146.40 L 433.98,126.69 Q 454.45,195.33 419.90,250.28 Q 371.90,220.56 343.37,192.52 L 365.43,182.19 A 132.00 132.00 0 0 0 272.09,124.98 A 32.00 32.00 0 0 1 279.89,61.46 Z" />
                </clipPath>
                <clipPath id="sched-hero-h12">
                  <path d="M 278.00,256.00 L 278.00,158.00 A 22.00 22.00 0 0 0 234.00,158.00 L 234.00,256.00 A 22.00 22.00 0 0 0 278.00,256.00 Z" />
                </clipPath>
                <clipPath id="sched-hero-h4">
                  <path d="M 244.34,274.66 L 310.49,315.99 A 22.00 22.00 0 0 0 333.81,278.68 L 267.66,237.34 A 22.00 22.00 0 0 0 244.34,274.66 Z" />
                </clipPath>

                <filter
                  id="sched-hero-drop"
                  x="-15%"
                  y="-15%"
                  width="130%"
                  height="130%"
                >
                  <feDropShadow
                    dx="0"
                    dy="16"
                    stdDeviation="18"
                    floodColor="#000000"
                    floodOpacity="0.42"
                  />
                </filter>

                <filter
                  id="sched-hero-beam-glow"
                  x="-30%"
                  y="-30%"
                  width="160%"
                  height="160%"
                >
                  <feGaussianBlur stdDeviation="4.5" result="blur" />
                  <feMerge>
                    <feMergeNode in="blur" />
                    <feMergeNode in="SourceGraphic" />
                  </feMerge>
                </filter>
              </defs>

              {/* Exact Concept A 3D Beveled Chrono Ring */}
              <g filter="url(#sched-hero-drop)" opacity="0.98">
                <g clipPath="url(#sched-hero-blue-clip)">
                  <path
                    d="M 455.24,273.43 A 200.00 200.00 0 1 1 204.24,62.81 L 213.55,97.59 A 164.00 164.00 0 1 0 419.38,270.29 Z"
                    fill="url(#sched-hero-blue-out)"
                  />
                  <path
                    d="M 419.38,270.29 A 164.00 164.00 0 1 1 213.55,97.59 L 222.87,132.36 A 128.00 128.00 0 1 0 383.51,267.16 Z"
                    fill="url(#sched-hero-blue-in)"
                  />
                  <path
                    d="M 410.11,312.09 A 164.00 164.00 0 1 1 174.00,113.97"
                    stroke="#C7DCFF"
                    strokeWidth="1.6"
                    strokeOpacity="0.48"
                    fill="none"
                  />
                </g>

                <g clipPath="url(#sched-hero-amber-clip)">
                  <path
                    d="M 215.02,23.59 A 236.00 236.00 0 0 1 486.84,305.07 L 416.42,290.10 A 164.00 164.00 0 0 0 227.52,94.49 Z"
                    fill="url(#sched-hero-amber-out)"
                  />
                  <path
                    d="M 227.52,94.49 A 164.00 164.00 0 0 1 416.42,290.10 L 345.99,275.13 A 92.00 92.00 0 0 0 240.02,165.40 Z"
                    fill="url(#sched-hero-amber-in)"
                  />
                  <path
                    d="M 275.99,93.22 A 164.00 164.00 0 0 1 419.60,244.56"
                    stroke="#FFE8C2"
                    strokeWidth="1.6"
                    strokeOpacity="0.52"
                    fill="none"
                  />
                </g>

                <g clipPath="url(#sched-hero-h4)">
                  <polygon
                    points="232.25,241.16 345.89,312.17 330.00,337.61 216.36,266.60"
                    fill="url(#sched-hero-hand-hi)"
                  />
                  <polygon
                    points="232.25,241.16 345.89,312.17 361.79,286.73 248.15,215.72"
                    fill="url(#sched-hero-hand-lo)"
                  />
                  <line
                    x1="256.00"
                    y1="256.00"
                    x2="338.01"
                    y2="307.24"
                    stroke="#FFE8C2"
                    strokeWidth="1.5"
                    strokeOpacity="0.50"
                  />
                </g>
                <g clipPath="url(#sched-hero-h12)">
                  <polygon
                    points="256.00,284.00 256.00,130.00 286.00,130.00 286.00,284.00"
                    fill="url(#sched-hero-hand-hi)"
                  />
                  <polygon
                    points="256.00,284.00 256.00,130.00 226.00,130.00 226.00,284.00"
                    fill="url(#sched-hero-hand-lo)"
                  />
                  <line
                    x1="256.00"
                    y1="256.00"
                    x2="256.00"
                    y2="139.30"
                    stroke="#FFE8C2"
                    strokeWidth="1.5"
                    strokeOpacity="0.52"
                  />
                </g>
                <circle cx="256" cy="256" r="22.0" fill="#FF6B00" />
                <circle
                  cx="256"
                  cy="256"
                  r="19.0"
                  fill="#FF8C2A"
                  fillOpacity="0.65"
                />
                <circle
                  cx="256"
                  cy="256"
                  r="15.5"
                  fill="url(#sched-hero-pivot)"
                />
              </g>

              {/* Animated Kinetic Ridge Highlight Beams */}
              <path
                d="M 410.11,312.09 A 164.00 164.00 0 1 1 174.00,113.97"
                pathLength={1000}
                fill="none"
                stroke="url(#sched-hero-blue-beam)"
                strokeWidth="3.2"
                strokeLinecap="round"
                strokeDasharray="190 810"
                filter="url(#sched-hero-beam-glow)"
              >
                <animate
                  attributeName="stroke-dashoffset"
                  from="1000"
                  to="0"
                  dur="5.5s"
                  repeatCount="indefinite"
                />
              </path>
              <path
                d="M 275.99,93.22 A 164.00 164.00 0 0 1 419.60,244.56"
                pathLength={1000}
                fill="none"
                stroke="#FFE4B5"
                strokeWidth="3.0"
                strokeLinecap="round"
                strokeDasharray="240 760"
                opacity="0.9"
                filter="url(#sched-hero-beam-glow)"
              >
                <animate
                  attributeName="stroke-dashoffset"
                  from="1000"
                  to="0"
                  dur="3.6s"
                  repeatCount="indefinite"
                />
              </path>
            </svg>
          </div>

          {/* Standalone Editorial Headline Below Logo */}
          <h1 className="brand-wordmark whitespace-nowrap text-center text-[clamp(2rem,min(8vw,6svh),3.5rem)] font-black tracking-tight leading-[1.08] text-zinc-950 dark:text-white select-none">
            Always{" "}
            <span className="bg-gradient-to-r from-[#FF6B00] via-[#FF9E44] to-[#0047FF] dark:from-[#FF6B00] dark:via-[#FF9E44] dark:to-[#4D82FF] bg-clip-text text-transparent">
              On Time
            </span>
          </h1>

          {/* 4. Primary Sign-In CTA Button */}
          <div className="relative z-20 mt-1 sm:mt-2 flex flex-col items-center gap-3 text-center">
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
                href={signInUrl(config.oidcLoginUrl ?? "", errorCode)}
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
        </div>
      </main>

      {isLocal && loginOpen && (
        <LocalSignInDialog
          login={authApi.login}
          onSignedIn={refetch}
          onClose={() => setLoginOpen(false)}
          defaultUsername="admin"
        />
      )}

      <footer className="relative z-10 mx-auto flex w-full max-w-6xl flex-col items-center gap-3 px-4 pb-6 pt-4 sm:px-6 sm:pb-8">
        <a
          href={LUIXTECH_PORTAL_URL}
          target="_blank"
          rel="noopener noreferrer"
          aria-label="Visit LuixTech"
          className="group flex flex-col items-center gap-1.5 opacity-90 transition-opacity hover:opacity-100"
        >
          <span className="text-[10px] font-semibold tracking-widest text-muted-foreground/70 uppercase">
            A product by
          </span>
          <LuixTechLogo size={22} showText />
        </a>
        <p className="text-xs text-muted-foreground/60">© 2026 Luix Scheduler</p>
      </footer>
    </div>
  );
}
