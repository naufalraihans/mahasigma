declare global {
  namespace App {
    interface Locals {
      hostKind: 'public' | 'admin';
    }

    interface PageData {
      hostKind: 'public' | 'admin';
    }
  }
}

export {};
