// Dev-only Russian overlay for the block catalog. The catalog comes from Go in
// English (the canonical language); in dev, when the UI language is 'ru', we
// overlay these labels/descriptions/help/option-labels by block type and field
// name. Production (lng === 'en') never touches this — it renders the Go labels
// directly. Any string not present here falls back to the English original.
import type { Block, CatalogField } from './types';

interface FieldOverlay {
  label?: string;
  help?: string;
  options?: Record<string, string>; // option value -> ru label
}
interface BlockOverlay {
  label?: string;
  description?: string;
  fields?: Record<string, FieldOverlay>; // field name -> overlay
}

const PARSE_MODE = { '': 'Без разметки' };

const RU: Record<string, BlockOverlay> = {
  // --- Triggers ---
  trigger_command: {
    label: 'Команда',
    description: 'Срабатывает на команду, например /start (с deep-link payload).',
    fields: {
      command: { label: 'Команда', help: 'Например /start' },
      payload_var: { label: 'Сохранить payload в переменную' },
    },
  },
  trigger_text: {
    label: 'Текст',
    description: 'Срабатывает на текстовое сообщение по правилу совпадения.',
    fields: {
      mode: { label: 'Режим', options: { exact: 'Точное совпадение', contains: 'Содержит', regex: 'Регулярное выражение', any: 'Любой текст' } },
      match: { label: 'Шаблон', help: 'Игнорируется при режиме «Любой текст»' },
    },
  },
  trigger_callback: {
    label: 'Нажата кнопка',
    description: 'Срабатывает при нажатии inline-кнопки. Режим «префикс» — для динамических кнопок (item:42).',
    fields: {
      mode: { label: 'Режим', options: { exact: 'Точное совпадение', prefix: 'По префиксу', any: 'Любая кнопка' } },
      data: { label: 'callback-данные' },
      save_var: { label: 'Сохранить payload в переменную' },
    },
  },
  trigger_media: {
    label: 'Получено медиа',
    description: 'Срабатывает, когда пользователь прислал медиа.',
    fields: {
      media_type: { label: 'Тип медиа', options: { '': 'Любое', photo: 'Фото', video: 'Видео', document: 'Документ', audio: 'Аудио', voice: 'Голосовое', animation: 'GIF', sticker: 'Стикер' } },
    },
  },
  trigger_my_chat_member: {
    label: 'Блок/разблок бота',
    description: 'Срабатывает, когда пользователь заблокировал или разблокировал бота.',
    fields: {
      event: { label: 'Событие', options: { '': 'Любое', blocked: 'Заблокировал', unblocked: 'Разблокировал' } },
    },
  },
  trigger_web_app_data: {
    label: 'Данные из Mini App',
    description: 'Срабатывает, когда Mini App присылает данные боту (Telegram.WebApp.sendData).',
    fields: { save_var: { label: 'Сохранить данные в переменную' } },
  },
  trigger_group_event: {
    label: 'Событие в группе',
    description: 'Срабатывает на вступление/выход участника или новый пост канала (бот должен быть в группе/канале).',
    fields: {
      event: { label: 'Событие', options: { '': 'Любое', member_joined: 'Участник вступил', member_left: 'Участник вышел', post: 'Новый пост' } },
    },
  },

  // --- Send ---
  send_message: {
    label: 'Сообщение',
    description: 'Отправить текст с опциональной клавиатурой.',
    fields: {
      text: { label: 'Текст' },
      parse_mode: { label: 'Разметка', options: PARSE_MODE },
      keyboard: { label: 'Клавиатура' },
    },
  },
  send_media: {
    label: 'Медиа',
    description: 'Отправить фото/видео/документ и т.п.',
    fields: {
      kind: { label: 'Тип', options: { photo: 'Фото', video: 'Видео', animation: 'GIF', document: 'Документ', audio: 'Аудио', voice: 'Голосовое' } },
      file_ref: { label: 'Файл (file_id или URL)' },
      caption: { label: 'Подпись' },
    },
  },
  edit_message: {
    label: 'Изменить сообщение',
    description: 'Отредактировать текст/клавиатуру сообщения, к которому относится апдейт.',
    fields: { text: { label: 'Новый текст' }, keyboard: { label: 'Клавиатура' } },
  },
  delete_message: {
    label: 'Удалить сообщение',
    description: 'Удалить сообщение, к которому относится апдейт.',
  },
  answer_callback: {
    label: 'Тост / алерт',
    description: 'Ответ на нажатие кнопки: всплывающая подсказка или модальное окно.',
    fields: { text: { label: 'Текст' }, alert: { label: 'Модальное окно (alert)' } },
  },
  send_location: {
    label: 'Геолокация',
    description: 'Отправить точку на карте.',
    fields: { lat: { label: 'Широта' }, lon: { label: 'Долгота' } },
  },
  send_contact: {
    label: 'Контакт',
    description: 'Отправить контакт (телефон + имя).',
    fields: { phone: { label: 'Телефон' }, first_name: { label: 'Имя' }, last_name: { label: 'Фамилия' } },
  },
  send_poll: {
    label: 'Опрос',
    description: 'Отправить опрос с вариантами ответа.',
    fields: { question: { label: 'Вопрос' }, options: { label: 'Варианты' }, anonymous: { label: 'Анонимный' }, multiple_answers: { label: 'Несколько ответов' } },
  },
  send_dice: {
    label: 'Кубик',
    description: 'Отправить анимированный кубик/дартс/слот.',
    fields: {
      emoji: { label: 'Эмодзи', options: { '🎲': '🎲 Кубик', '🎯': '🎯 Дартс', '🏀': '🏀 Баскетбол', '⚽': '⚽ Футбол', '🎳': '🎳 Боулинг', '🎰': '🎰 Слот' } },
    },
  },
  chat_action: {
    label: 'Статус «печатает…»',
    description: 'Показать действие: печатает, отправляет фото и т.п.',
    fields: {
      action: { label: 'Действие', options: { typing: 'печатает', upload_photo: 'отправляет фото', upload_document: 'отправляет файл', record_voice: 'записывает голосовое' } },
    },
  },
  pin_message: {
    label: 'Закрепить',
    description: 'Закрепить сообщение, к которому относится апдейт.',
    fields: { disable_notification: { label: 'Без уведомления' } },
  },
  unpin_message: {
    label: 'Открепить',
    description: 'Открепить сообщение, к которому относится апдейт.',
  },
  send_album: {
    label: 'Альбом',
    description: 'Отправить 2–10 медиа одной группой (альбомом).',
    fields: { items: { label: 'Медиа', help: 'От 2 до 10 фото/видео/документов/аудио' } },
  },
  forward_message: {
    label: 'Переслать',
    description: 'Переслать текущее сообщение в другой чат (с пометкой «переслано»).',
    fields: { to_chat: { label: 'Куда (chat_id или @username)' } },
  },
  copy_message: {
    label: 'Копировать',
    description: 'Скопировать текущее сообщение в другой чат (без пометки «переслано»).',
    fields: { to_chat: { label: 'Куда (chat_id или @username)' } },
  },
  set_reaction: {
    label: 'Реакция',
    description: 'Поставить эмодзи-реакцию на сообщение (пустое — убрать реакцию).',
    fields: { emoji: { label: 'Эмодзи', options: { '': 'Убрать реакцию' } }, big: { label: 'Большая анимация' } },
  },
  dynamic_keyboard: {
    label: 'Динамическая клавиатура',
    description: 'Сообщение с inline-кнопками, построенными из списка: по кнопке на элемент. В шаблонах кнопки доступны {{var._item}} и {{var._index}}.',
    fields: {
      text: { label: 'Текст' },
      parse_mode: { label: 'Разметка', options: PARSE_MODE },
      list: { label: 'Переменная-список' },
      button_text: { label: 'Текст кнопки', help: 'Например {{var._item}}' },
      button_callback: { label: 'callback кнопки', help: 'Лимит 64 байта — для длинных значений берите {{var._index}}, напр. pick:{{var._index}}' },
      columns: { label: 'Кнопок в ряд', help: 'По умолчанию 1' },
    },
  },
  send_to_chat: {
    label: 'Сообщение в чат',
    description: 'Отправить составленный текст в произвольный чат (админ-группа, канал) — уведомление/лид-алерт.',
    fields: {
      to_chat: { label: 'Чат (chat_id или @username)' },
      text: { label: 'Текст' },
      parse_mode: { label: 'Разметка', options: PARSE_MODE },
      keyboard: { label: 'Клавиатура' },
    },
  },

  // --- Input ---
  collect_input: {
    label: 'Спросить и сохранить',
    description: 'Задать вопрос, проверить ответ и сохранить в переменную.',
    fields: {
      prompt: { label: 'Вопрос' },
      var_name: { label: 'Переменная' },
      input_type: { label: 'Тип ввода', options: { text: 'Текст', number: 'Число', email: 'Email', phone: 'Телефон', photo: 'Фото', geo: 'Геолокация' } },
    },
  },

  // --- Logic ---
  condition: {
    label: 'Условие',
    description: 'Ветвление по сравнению двух значений.',
    fields: {
      left: { label: 'Значение' },
      op: { label: 'Оператор', options: { '==': 'равно', '!=': 'не равно', contains: 'содержит' } },
      right: { label: 'Сравнить с' },
    },
  },
  set_variable: {
    label: 'Переменная',
    description: 'Присвоить или изменить переменную (счётчики, баллы, корзина).',
    fields: {
      name: { label: 'Имя' },
      op: { label: 'Операция', options: { set: 'присвоить', add: '+ прибавить', sub: '− вычесть', mul: '× умножить', div: '÷ разделить' } },
      value: { label: 'Значение' },
    },
  },
  list_op: {
    label: 'Список / коллекция',
    description: 'Операции над списком (корзина, теги, вишлист): добавить, удалить, длина, содержит, объединить.',
    fields: {
      list: { label: 'Переменная-список' },
      op: { label: 'Операция', options: { append: 'Добавить в конец', prepend: 'Добавить в начало', remove: 'Удалить значение', clear: 'Очистить', length: 'Длина → переменная', get: 'Элемент по индексу → переменная', join: 'Объединить в строку → переменная', contains: 'Содержит? (true/false) → переменная' } },
      value: { label: 'Значение / индекс', help: 'Элемент для add/remove/contains или индекс для get' },
      save_to: { label: 'Сохранить результат в', help: 'Для length/get/join/contains' },
      separator: { label: 'Разделитель (join)', help: 'По умолчанию «, »' },
    },
  },
  random_branch: {
    label: 'Случайная ветка / A-B',
    description: 'Случайный выбор ветки по весам (A/B-тест).',
    fields: { weights: { label: 'Веток и веса' } },
  },
  delay: {
    label: 'Задержка',
    description: 'Пауза перед следующим шагом.',
    fields: { seconds: { label: 'Секунд' } },
  },
  goto: {
    label: 'Перейти к',
    description: 'Безусловный переход к другой ноде.',
    fields: { target: { label: 'Целевая нода' } },
  },

  // --- Users ---
  forced_subscription: {
    label: 'Обязательная подписка',
    description: 'Проверка подписки на каналы (бот должен быть админом). Гейт с кнопкой перепроверки.',
    fields: {
      channels: { label: 'Каналы', help: '@username или -100… id' },
      message: { label: 'Текст гейта' },
      recheck_button: { label: 'Текст кнопки' },
    },
  },

  // --- Integration ---
  http_request: {
    label: 'HTTP-запрос',
    description: 'Запрос к внешнему API, ответ → переменные по JSON-путям.',
    fields: {
      method: { label: 'Метод' },
      url: { label: 'URL' },
      headers: { label: 'Заголовки' },
      body: { label: 'Тело' },
      save_to: { label: 'JSON-путь → переменная' },
    },
  },
  code: {
    label: 'Код (JS)',
    description: 'Произвольная логика на JavaScript в песочнице: vars (r/w), user (r/o), return true/false.',
    fields: { lang: { label: 'Язык' }, source: { label: 'Код' } },
  },

  // --- Payment (Telegram Stars) ---
  trigger_payment: {
    label: 'Платёж получен',
    description: 'Срабатывает на успешный платёж вне ожидания инвойса. Детали — в переменных _payment_payload / _payment_amount / _payment_charge_id.',
  },
  stars_invoice: {
    label: 'Оплата Stars',
    description: 'Счёт на оплату в Telegram Stars (XTR).',
    fields: {
      title: { label: 'Название' },
      description: { label: 'Описание' },
      amount_xtr: { label: 'Сумма (XTR)' },
      payload: { label: 'ID товара', help: 'Стабильный id того, что продаётся; оплаты сверяются с ним. Пусто = id этого блока.' },
    },
  },
  refund_payment: {
    label: 'Возврат платежа',
    description: 'Возвращает платёж Stars обратно юзеру.',
    fields: {
      charge_id: { label: 'ID транзакции', help: 'Пусто = последний платёж юзера ({{var._payment_charge_id}}).' },
    },
  },
};

// localizeBlock returns the block with Russian labels overlaid when lng === 'ru'.
// For any other language it returns the block untouched (English from Go).
export function localizeBlock(block: Block, lng: string): Block {
  if (lng !== 'ru') return block;
  const o = RU[block.type];
  if (!o) return block;
  const fields: CatalogField[] = (block.fields ?? []).map((f) => {
    const fo = o.fields?.[f.name];
    if (!fo) return f;
    return {
      ...f,
      label: fo.label ?? f.label,
      help: fo.help ?? f.help,
      options: f.options?.map((opt) => ({ ...opt, label: fo.options?.[opt.value] ?? opt.label })),
    };
  });
  return {
    ...block,
    label: o.label ?? block.label,
    description: o.description ?? block.description,
    fields,
  };
}
