export type ToastType = 'info' | 'success' | 'error';

export interface ToastItem {
  id: number;
  message: string;
  type: ToastType;
}

let nextId = 1;
let items = $state<ToastItem[]>([]);

export const toast = {
  get items() {
    return items;
  },
  show(message: string, type: ToastType = 'info', duration = 2800) {
    const id = nextId++;
    items = [...items, { id, message, type }];
    setTimeout(() => {
      items = items.filter((item) => item.id !== id);
    }, duration);
  },
  dismiss(id: number) {
    items = items.filter((item) => item.id !== id);
  },
};