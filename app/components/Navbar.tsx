"use client";
import React, { useState } from "react";
import { useSession, signOut } from "next-auth/react";
import Link from "next/link";
import ProfileSettingsModal from "./ProfileSettingsModal";
import { Button } from "./ui/Button";
import { Settings } from "lucide-react";

export default function Navbar() {
    const { data: session } = useSession();
    const [showProfileModal, setShowProfileModal] = useState(false);
    const [isMobileMenuOpen, setIsMobileMenuOpen] = useState(false);

    return (
        <>
            <nav className="navbar">
                <div className="container mx-auto px-4 lg:px-6 h-16 lg:h-20 flex items-center justify-between">
                    <Link href="/" className="flex items-center gap-3 group">
                        <div className="navbar-logo">
                            <img 
                                src="/favicon.ico" 
                                alt="Logo" 
                                className="w-12 h-12" 
                            />
                        </div>
                        <div className="flex flex-col leading-none">
                            <span className="text-2xl font-bold tracking-tighter">
                                <span className="gradient-text">Jellypick</span>
                            </span>
                            <span className="text-[10px] font-medium text-slate-500 dark:text-slate-400 italic hidden sm:block">
                                Le film était presque parfait
                            </span>
                        </div>
                    </Link>

                    <button
                        className="lg:hidden w-10 h-10 flex items-center justify-center rounded-lg hover:bg-slate-100 dark:hover:bg-slate-800 transition-colors"
                        onClick={() => setIsMobileMenuOpen(!isMobileMenuOpen)}
                    >
                        <div className="space-y-1.5">
                            <span className={`block w-6 h-0.5 bg-slate-700 dark:bg-slate-300 transition-all ${isMobileMenuOpen ? "rotate-45 translate-y-2" : ""}`} />
                            <span className={`block w-6 h-0.5 bg-slate-700 dark:bg-slate-300 transition-all ${isMobileMenuOpen ? "opacity-0" : ""}`} />
                            <span className={`block w-6 h-0.5 bg-slate-700 dark:bg-slate-300 transition-all ${isMobileMenuOpen ? "-rotate-45 -translate-y-2" : ""}`} />
                        </div>
                    </button>

                    {session && (
                        <div className="hidden lg:flex items-center gap-4">
                            <Link href="/dashboard" className="navbar-menu-item">
                                Dashboard
                            </Link>
                            <div className="flex items-center gap-3 pl-4 border-l border-slate-200 dark:border-slate-800">
                                <span className="text-sm font-medium text-slate-700 dark:text-slate-300">
                                    {session.user?.name}
                                </span>
                                <button
                                    onClick={() => setShowProfileModal(true)}
                                    className="navbar-profile-btn"
                                    aria-label="Paramètres"
                                >
                                    <Settings className="w-6 h-6" />
                                </button>
                                <Button
                                    variant="ghost"
                                    size="sm"
                                    onClick={() => signOut({ callbackUrl: "/" })}
                                    className="!text-red-500 hover:!bg-red-50 dark:!text-red-400 dark:hover:!bg-red-900/20"
                                >
                                    Déconnexion
                                </Button>
                            </div>
                        </div>
                    )}

                    {isMobileMenuOpen && session && (
                        <div className="navbar-mobile-menu">
                            <div className="p-4 space-y-3">
                                <Link
                                    href="/dashboard"
                                    className="block px-4 py-3 rounded-lg text-slate-700 dark:text-slate-300 hover:bg-slate-100 dark:hover:bg-slate-800 transition-colors"
                                    onClick={() => setIsMobileMenuOpen(false)}
                                >
                                    Dashboard
                                </Link>
                                <button
                                    onClick={() => {
                                        setShowProfileModal(true);
                                        setIsMobileMenuOpen(false);
                                    }}
                                    className="w-full text-left px-4 py-3 rounded-lg text-slate-700 dark:text-slate-300 hover:bg-slate-100 dark:hover:bg-slate-800 transition-colors flex items-center gap-2"
                                >
                                    <Settings className="w-5 h-5" /> Paramètres
                                </button>
                                <div className="border-t border-slate-100 dark:border-slate-800 my-2" />
                                <button
                                    onClick={() => signOut({ callbackUrl: "/" })}
                                    className="w-full text-left px-4 py-3 rounded-lg text-red-500 hover:bg-red-50 dark:text-red-400 dark:hover:bg-red-900/20 transition-colors"
                                >
                                    Déconnexion
                                </button>
                            </div>
                        </div>
                    )}
                </div>
            </nav>
            {showProfileModal && <ProfileSettingsModal onClose={() => setShowProfileModal(false)} />}
        </>
    );
}