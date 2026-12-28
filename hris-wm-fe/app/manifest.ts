import type { MetadataRoute } from "next";

export default function manifest(): MetadataRoute.Manifest {
  return {
    name: "People Space | WM Center",
    short_name: "People Space",
    description: "People Space employee services and workspace.",
    start_url: "/home",
    scope: "/",
    display: "standalone",
    background_color: "#ffffff",
    theme_color: "#172c49",
    icons: [
      {
        src: "/brand/wm-center-logo.png",
        sizes: "192x192",
        type: "image/png",
      },
      {
        src: "/brand/peeps-logo.jpg",
        sizes: "192x192",
        type: "image/jpeg",
      },
    ],
  };
}
