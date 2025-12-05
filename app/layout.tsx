import type { Metadata } from "next";
import { Inter } from "next/font/google";
import { Providers } from "./providers"; // Vérifie que ce fichier existe et exporte SessionProvider
import { ThemeProvider } from "./providers/ThemeProvider";
import "./globals.css";

const inter = Inter({ subsets: ["latin"] });

export const metadata: Metadata = {
    title: "Jellypick",
    description: "Le film était presque parfait.",
};

export default function RootLayout({
    children,
}: {
    children: React.ReactNode;
}) {
    return (
        <html lang="fr" suppressHydrationWarning>
            <body className={inter.className}>
                <Providers>
                    <ThemeProvider>{children}</ThemeProvider>
                </Providers>
            </body>
        </html>
    );
}
