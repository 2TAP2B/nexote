import type { Metadata, Viewport } from "next";
import { Inter, JetBrains_Mono, Lora } from "next/font/google";
import { ThemeProvider } from "next-themes";
import { isAndroidApp } from "@/lib/app-info";
import OfflineStatus from "@/lib/offline-status";
import ServiceWorkerRegister from "@/components/ServiceWorkerRegister";
import NoticeToast from "@/components/NoticeToast";
import "./globals.css";

// Inter for the app shell UI, Lora for editor headings (serif gives notes a
// warmer, more "note-taking" feel), JetBrains Mono for code. The CSS
// variables they expose are wired into both Tailwind tokens and Crepe's font
// variables in globals.css.
const inter = Inter({
  subsets: ["latin"],
  variable: "--font-sans",
  display: "swap",
});
const lora = Lora({
  subsets: ["latin"],
  variable: "--font-serif",
  display: "swap",
});
const mono = JetBrains_Mono({
  subsets: ["latin"],
  variable: "--font-mono",
  display: "swap",
});

export const metadata: Metadata = {
  title: "Nexote",
  description: "A markdown note-taking app powered by Milkdown.",
  manifest: "/manifest.webmanifest",
  appleWebApp: {
    capable: true,
    statusBarStyle: "black-translucent",
    title: "Nexote",
  },
  icons: {
    icon: "/icon.svg",
    // Full-bleed: iOS rounds the corners itself (transparent ones turn black).
    apple: "/apple-touch-icon.png",
  },
};

export const viewport: Viewport = {
  themeColor: "#1a1d29",
  width: "device-width",
  initialScale: 1,
  maximumScale: 1,
  userScalable: false,
  viewportFit: "cover",
};

// Mirrors the start-up prefetch in lib/api.ts (same storage key and route).
const START_BATCH_SCRIPT = `try{var p=JSON.parse(localStorage.getItem('nexote:start-reads')||'[]');if(Array.isArray(p)&&p.length){window.__nexoteStartBatch=fetch('/api/local/batch',{method:'POST',headers:{'Content-Type':'application/json'},body:JSON.stringify({paths:p})}).then(function(r){return r.ok?r.json():null}).catch(function(){return null})}}catch(e){}`;

export default function RootLayout({
  children,
}: {
  children: React.ReactNode;
}) {
  return (
    <html
      lang="en"
      suppressHydrationWarning
      className={[inter.variable, lora.variable, mono.variable].join(" ")}
    >
      <head>
        {/* Apply the saved color scheme before paint to avoid FOUC. */}
        <script
          dangerouslySetInnerHTML={{
            __html: `try{var s=localStorage.getItem('nexote:color-scheme');if(s&&s!=='default'){document.documentElement.classList.add('scheme-'+s)}}catch(e){}`,
          }}
        />
        {/* Android app: the start's data is asked for right away, while the
            app's scripts still load (lib/api.ts takes the answer). */}
        {isAndroidApp && <script dangerouslySetInnerHTML={{ __html: START_BATCH_SCRIPT }} />}
      </head>
      <body>
        <ThemeProvider
          attribute="class"
          defaultTheme="system"
          enableSystem
          disableTransitionOnChange
        >
          {children}
          {/* The offline indicator reports the service worker's sync; the
              Android app has neither (its engine is on the device). */}
          {!isAndroidApp && <OfflineStatus />}
          <NoticeToast />
          <ServiceWorkerRegister />
        </ThemeProvider>
      </body>
    </html>
  );
}