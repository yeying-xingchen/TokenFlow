/** @type {import('tailwindcss').Config} */
export default {
  content: ['./index.html', './src/**/*.{vue,js,ts,jsx,tsx}'],
  darkMode: 'class',
  theme: {
    extend: {
      colors: {
        paper: '#faf9f5',
        primary: {
          50: '#fff4ef',
          100: '#ffe6dc',
          200: '#ffcbba',
          300: '#ffa38a',
          400: '#f47b61',
          500: '#db503a',
          600: '#c43e29',
          700: '#a43020',
          800: '#882c20',
          900: '#722a20',
          950: '#3c130f'
        },
        gray: {
          50: '#f8f8f5',
          100: '#f2f2ee',
          200: '#e6e5df',
          300: '#d5d5cd',
          400: '#a2a29a',
          500: '#72736c',
          600: '#575951',
          700: '#42443e',
          800: '#2d302b',
          900: '#20221f',
          950: '#131512'
        },
        dark: {
          50: '#f8f8f5',
          100: '#eeeeed',
          200: '#deded9',
          300: '#c4c6c1',
          400: '#9fa39e',
          500: '#808480',
          600: '#545955',
          700: '#393d3a',
          800: '#292c2a',
          900: '#1c1f1d',
          950: '#141615'
        },
        // 辅助色 - 深蓝灰
        accent: {
          50: '#f8fafc',
          100: '#f1f5f9',
          200: '#e2e8f0',
          300: '#cbd5e1',
          400: '#94a3b8',
          500: '#64748b',
          600: '#475569',
          700: '#334155',
          800: '#1e293b',
          900: '#0f172a',
          950: '#020617'
        }
      },
      fontFamily: {
        display: ['Georgia', 'Songti SC', 'Noto Serif CJK SC', 'STSong', 'SimSun', 'serif'],
        sans: [
          'system-ui',
          '-apple-system',
          'BlinkMacSystemFont',
          'Segoe UI',
          'Roboto',
          'Helvetica Neue',
          'Arial',
          'PingFang SC',
          'Hiragino Sans GB',
          'Microsoft YaHei',
          'sans-serif'
        ],
        mono: ['ui-monospace', 'SFMono-Regular', 'Menlo', 'Monaco', 'Consolas', 'monospace']
      },
      boxShadow: {
        glass: '0 8px 32px rgba(0, 0, 0, 0.08)',
        'glass-sm': '0 4px 16px rgba(0, 0, 0, 0.06)',
        glow: '0 0 20px rgba(196, 62, 41, 0.25)',
        'glow-lg': '0 0 40px rgba(196, 62, 41, 0.35)',
        card: '0 1px 3px rgba(0, 0, 0, 0.04), 0 1px 2px rgba(0, 0, 0, 0.06)',
        'card-hover': '0 10px 40px rgba(0, 0, 0, 0.08)',
        'inner-glow': 'inset 0 1px 0 rgba(255, 255, 255, 0.1)'
      },
      backgroundImage: {
        'gradient-radial': 'radial-gradient(var(--tw-gradient-stops))',
        'gradient-primary': 'linear-gradient(135deg, #db503a 0%, #c43e29 100%)',
        'gradient-dark': 'linear-gradient(135deg, #292c2a 0%, #1c1f1d 100%)',
        'gradient-glass':
          'linear-gradient(135deg, rgba(255,255,255,0.1) 0%, rgba(255,255,255,0.05) 100%)',
        'mesh-gradient':
          'radial-gradient(at 40% 20%, rgba(196, 62, 41, 0.12) 0px, transparent 50%), radial-gradient(at 80% 0%, rgba(126, 125, 108, 0.08) 0px, transparent 50%), radial-gradient(at 0% 50%, rgba(196, 62, 41, 0.08) 0px, transparent 50%)'
      },
      animation: {
        'fade-in': 'fadeIn 0.3s ease-out',
        'slide-up': 'slideUp 0.3s ease-out',
        'slide-down': 'slideDown 0.3s ease-out',
        'slide-in-right': 'slideInRight 0.3s ease-out',
        'scale-in': 'scaleIn 0.2s ease-out',
        'pulse-slow': 'pulse 3s cubic-bezier(0.4, 0, 0.6, 1) infinite',
        shimmer: 'shimmer 2s linear infinite',
        glow: 'glow 2s ease-in-out infinite alternate'
      },
      keyframes: {
        fadeIn: {
          '0%': { opacity: '0' },
          '100%': { opacity: '1' }
        },
        slideUp: {
          '0%': { opacity: '0', transform: 'translateY(10px)' },
          '100%': { opacity: '1', transform: 'translateY(0)' }
        },
        slideDown: {
          '0%': { opacity: '0', transform: 'translateY(-10px)' },
          '100%': { opacity: '1', transform: 'translateY(0)' }
        },
        slideInRight: {
          '0%': { opacity: '0', transform: 'translateX(20px)' },
          '100%': { opacity: '1', transform: 'translateX(0)' }
        },
        scaleIn: {
          '0%': { opacity: '0', transform: 'scale(0.95)' },
          '100%': { opacity: '1', transform: 'scale(1)' }
        },
        shimmer: {
          '0%': { backgroundPosition: '-200% 0' },
          '100%': { backgroundPosition: '200% 0' }
        },
        glow: {
          '0%': { boxShadow: '0 0 20px rgba(196, 62, 41, 0.25)' },
          '100%': { boxShadow: '0 0 30px rgba(196, 62, 41, 0.4)' }
        }
      },
      backdropBlur: {
        xs: '2px'
      },
      borderRadius: {
        '4xl': '2rem'
      }
    }
  },
  plugins: []
}
