/**
 * AI Search Button Component - Shared between Hero and Material templates
 * 
 * This module provides the core functionality for the AI search toggle button.
 * Template-specific configurations are passed via the init function.
 */

(function() {
    'use strict';

    // Default configuration
    const defaultConfig = {
        debug: false, // Debug logging disabled for production
        loginModalFunction: null, // Must be provided by template
        resetButtonOnModalClose: true, // Enable modal reset by default
        handleFormSubmission: true // Enable localStorage form handling by default
    };

    let config = {};
    let classicBtn = null;
    let aiBtn = null;


    /**
     * Initialize the AI search button component
     * @param {Object} templateConfig - Template-specific configuration
     */
    function init(templateConfig = {}) {
        // Merge template config with defaults
        config = Object.assign({}, defaultConfig, templateConfig);

        // Get button elements
        classicBtn = document.getElementById('classicBtn');
        aiBtn = document.getElementById('aiBtn');

        // Only proceed if both buttons exist
        if (classicBtn && aiBtn) {
            setupEventListeners();
            setupModalHandlers();
        }
    }

    /**
     * Set up the main event listeners for the buttons
     */
    function setupEventListeners() {
        // Classic button click handler
        classicBtn.addEventListener('click', function() {
            classicBtn.classList.add('active');
            aiBtn.classList.remove('active');
        });

        // AI button click handler
        aiBtn.addEventListener('click', function() {
            aiBtn.classList.add('active');
            classicBtn.classList.remove('active');

            handleAISearchClick();
        });
    }

    /**
     * Handle AI search button click logic
     */
    function handleAISearchClick() {
        // Track AI search button click
        if (window.IREGATracking) {
            window.IRESendEvent?.('search_with_ai_templated');
        }

        // WEB-1878: 'hop-public-pages' sends everyone straight into CoreHome search,
        // registered or not. CoreHome asks for registration when the journey needs it.
        if (window.coreHomePublicSearchUrl) {
            localStorage.removeItem('ai_search_flag');
            window.location.href = window.coreHomePublicSearchUrl;
            return;
        }

        // Check if user has core_home_redirect cookie (logged in via AI search)
        if (document.cookie.split(';').some(function(item) {
            return item.trim().indexOf('core_home_redirect=') === 0;
        })) {
            // User is logged in via AI search, redirect to core home search
            if (window.coreHomeSearchUrl) {
                window.location.href = window.coreHomeSearchUrl;
            }
        } else {
            // User is not logged in, show login modal
            // Set localStorage flag to track AI search origin
            localStorage.setItem('ai_search_flag', 'true');
            
            if (config.loginModalFunction && typeof config.loginModalFunction === 'function') {
                config.loginModalFunction({"titlehtml": "Register To Search With AI"});
            }
        }
    }

    /**
     * Set up modal-related event handlers
     * Both modal reset and form submission handling are enabled by default
     */
    function setupModalHandlers() {
        // Set up modal handlers (enabled by default for both templates)
        if (!config.resetButtonOnModalClose && !config.handleFormSubmission) {
            return;
        }

        // Handle form submission if requested
        if (config.handleFormSubmission) {
            $(document).on('submit', '.modal-login-form', function() {
                var aiSearchFlag = localStorage.getItem('ai_search_flag');
                if (aiSearchFlag === 'true') {
                    $('#ai_search_flag_input').val('true');
                    localStorage.removeItem('ai_search_flag'); // Clear after use
                }
            });
        }

        // Handle modal close if requested
        if (config.resetButtonOnModalClose) {
            $(document).on('hidden.bs.modal', '#login_modal', function() {
                // Clear AI search flag from localStorage when modal is closed
                localStorage.removeItem('ai_search_flag');
                
                // Reset AI search button highlighting when modal is closed
                if (classicBtn && aiBtn) {
                    classicBtn.classList.add('active');
                    aiBtn.classList.remove('active');
                }
            });
        }
    }

    /**
     * Public API
     */
    window.AISearchButton = {
        init: init,
        // Expose elements for external access if needed
        getElements: function() {
            return {
                classicBtn: classicBtn,
                aiBtn: aiBtn
            };
        }
    };

})();
